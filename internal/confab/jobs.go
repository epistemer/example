package confab

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/epistemer/errors"
	"github.com/jackc/pgx/v5"
)

// Jobs are Confab's hand-written scheduler (neozp roadmap I4): a row in
// `job` per (name, key), claimed with FOR UPDATE SKIP LOCKED, so any number
// of processes may run it against one database and each due job runs in one
// of them. It is at-least-once: a handler that dies, or takes longer than
// the lease, is run again, so a handler must be safe to repeat.

// Job is a claimed job.
type Job struct {
	ID       int64
	Name     string
	Key      string
	RunAt    time.Time
	Attempts int
}

// JobHandler runs one job. An error retries it with a growing delay until
// the job's attempts run out.
type JobHandler func(ctx context.Context, j Job) error

// Moved is what a handler returns when the job's date moved while it was
// planned or running: the job is queued again for At, with its attempts
// reset. (Schedule leaves a running job alone, so the handler is the one that
// notices.)
type Moved struct{ At time.Time }

func (m Moved) Error() string { return "jobs: moved to " + m.At.UTC().Format(time.RFC3339) }

// Schedule makes (name, key) run at runAt: a new job, or the same one moved
// (and made fresh again if it had finished). A job being run now is left
// alone, and false says so.
func (s *Store) Schedule(ctx context.Context, name, key string, runAt time.Time) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO job (name, key, run_at) VALUES ($1, $2, $3)
		ON CONFLICT (name, key) DO UPDATE
		   SET run_at = EXCLUDED.run_at, state = 'queued', attempts = 0,
		       locked_until = NULL, last_error = '', finished_at = NULL
		 WHERE job.state <> 'running'`, name, key, runAt)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// Unschedule withdraws a job that hasn't started.
func (s *Store) Unschedule(ctx context.Context, name, key string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM job WHERE name = $1 AND key = $2 AND state <> 'running'`, name, key)
	return err
}

// JobState is a job as the activity page and the tests see it.
type JobState struct {
	Name, Key, State, LastError string
	RunAt                       time.Time
	Attempts                    int
}

// JobOf reads one job; ErrNotFound if there is none.
func (s *Store) JobOf(ctx context.Context, name, key string) (JobState, error) {
	var j JobState
	err := s.pool.QueryRow(ctx, `SELECT name, key, state, last_error, run_at, attempts FROM job WHERE name = $1 AND key = $2`, name, key).
		Scan(&j.Name, &j.Key, &j.State, &j.LastError, &j.RunAt, &j.Attempts)
	return j, missing(err)
}

// JobRunner runs due jobs until its context ends.
type JobRunner struct {
	Store    *Store
	Handlers map[string]JobHandler
	Log      *slog.Logger
	// Poll is how long to wait when nothing is due; Wake ends the wait at
	// once (a Schedule in this process). Lease is how long a claim lasts.
	Poll  time.Duration
	Lease time.Duration
	Wake  <-chan struct{}
	Now   func() time.Time
}

func (r *JobRunner) defaults() {
	if r.Poll == 0 {
		r.Poll = 30 * time.Second
	}
	if r.Lease == 0 {
		r.Lease = 5 * time.Minute
	}
	if r.Log == nil {
		r.Log = slog.Default()
	}
	if r.Now == nil {
		r.Now = time.Now
	}
}

// Run claims and runs due jobs one at a time. It returns when ctx ends, after
// the job it is running has returned: a handler gets ctx, so a shutdown tells
// it to stop, and a job it leaves unfinished is claimed again when its lease
// ends (in this process after the restart, or in another).
func (r *JobRunner) Run(ctx context.Context) error {
	r.defaults()
	for ctx.Err() == nil {
		if n, err := r.RunDue(ctx); err != nil && ctx.Err() == nil {
			r.Log.Error("jobs: claim", "err", err)
		} else if n > 0 {
			continue
		}
		t := time.NewTimer(r.wait(ctx))
		select {
		case <-ctx.Done():
			t.Stop()
			return nil
		case <-r.Wake:
		case <-t.C:
		}
		t.Stop()
	}
	return nil
}

// wait is how long to sleep: until the next queued job is due, but no
// longer than Poll (a lease may end, or another process schedule one).
func (r *JobRunner) wait(ctx context.Context) time.Duration {
	var next *time.Time
	if err := r.Store.pool.QueryRow(ctx, `SELECT min(run_at) FROM job WHERE state = 'queued' AND name = ANY($1)`, r.names()).Scan(&next); err != nil || next == nil {
		return r.Poll
	}
	d := next.Sub(r.Now())
	switch {
	case d < 100*time.Millisecond:
		return 100 * time.Millisecond
	case d > r.Poll:
		return r.Poll
	}
	return d
}

// RunDue runs every job that is due now, and returns how many it ran.
func (r *JobRunner) RunDue(ctx context.Context) (int, error) {
	r.defaults()
	n := 0
	for ctx.Err() == nil {
		j, ok, err := r.claim(ctx)
		if err != nil || !ok {
			return n, err
		}
		r.run(ctx, j)
		n++
	}
	return n, nil
}

func (r *JobRunner) claim(ctx context.Context) (Job, bool, error) {
	var j Job
	// A job whose lease ended with its attempts spent (a handler that kills
	// the process, say) has failed: it isn't claimed once more for ever.
	if _, err := r.Store.pool.Exec(ctx, `
		UPDATE job SET state = 'failed', locked_until = NULL, last_error = 'attempts exhausted'
		 WHERE name = ANY($2) AND state = 'running' AND locked_until < $1 AND attempts >= max_attempts`, r.Now(), r.names()); err != nil {
		return Job{}, false, err
	}
	err := r.Store.pool.QueryRow(ctx, `
		UPDATE job SET state = 'running', attempts = attempts + 1, locked_until = $2
		 WHERE id = (SELECT id FROM job
		              WHERE name = ANY($3)
		                AND ((state = 'queued' AND run_at <= $1) OR (state = 'running' AND locked_until < $1))
		              ORDER BY run_at FOR UPDATE SKIP LOCKED LIMIT 1)
		RETURNING id, name, key, run_at, attempts`, r.Now(), r.Now().Add(r.Lease), r.names()).
		Scan(&j.ID, &j.Name, &j.Key, &j.RunAt, &j.Attempts)
	if err == pgx.ErrNoRows {
		return Job{}, false, nil
	}
	return j, err == nil, err
}

// names are the jobs this runner has a handler for; it claims no other.
func (r *JobRunner) names() []string {
	out := make([]string, 0, len(r.Handlers))
	for n := range r.Handlers {
		out = append(out, n)
	}
	return out
}

func (r *JobRunner) run(ctx context.Context, j Job) {
	h, ok := r.Handlers[j.Name]
	var err error
	if !ok {
		err = errNoHandler
	} else {
		err = r.call(ctx, h, j)
	}
	// The outcome is written even when ctx has ended: a job that finished
	// must not run again for want of a context. Each write names the attempt
	// it is for, so a run that outlived its lease can't overwrite the claim
	// that took the job over.
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	var moved Moved
	switch {
	case err == nil:
		_, err = r.Store.pool.Exec(wctx, `UPDATE job SET state = 'done', locked_until = NULL, finished_at = $2 WHERE id = $1 AND attempts = $3`, j.ID, r.Now(), j.Attempts)
	case errors.As(err, &moved):
		_, err = r.Store.pool.Exec(wctx, `UPDATE job SET state = 'queued', run_at = $2, attempts = 0, locked_until = NULL WHERE id = $1 AND attempts = $3`, j.ID, moved.At.Truncate(time.Microsecond), j.Attempts)
	case ctx.Err() != nil:
		// Shutdown interrupted it: leave it running; the lease frees it.
		return
	default:
		r.Log.Error("jobs: run", "name", j.Name, "key", j.Key, "attempt", j.Attempts, "err", err)
		_, err = r.Store.pool.Exec(wctx, `
			UPDATE job SET locked_until = NULL, last_error = $3,
			       state = CASE WHEN attempts >= max_attempts THEN 'failed' ELSE 'queued' END,
			       run_at = CASE WHEN attempts >= max_attempts THEN run_at ELSE $2 END
			 WHERE id = $1 AND attempts = $4`, j.ID, r.Now().Add(backoff(j.Attempts)), err.Error(), j.Attempts)
	}
	if err != nil {
		r.Log.Error("jobs: record outcome", "name", j.Name, "err", err)
	}
}

// call runs a handler, turning a panic into the job's error: a bug in one job
// fails that job, not the server and every other job with it.
func (r *JobRunner) call(ctx context.Context, h JobHandler, j Job) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("jobs: %s panicked: %v", j.Name, p)
		}
	}()
	return h(ctx, j)
}

var errNoHandler = errNoHandlerT{}

type errNoHandlerT struct{}

func (errNoHandlerT) Error() string { return "no handler for this job" }

// backoff is 30s, 1m, 2m, 4m, ... for the attempt just made.
func backoff(attempt int) time.Duration {
	if attempt > 10 {
		attempt = 10
	}
	return 30 * time.Second << (attempt - 1)
}
