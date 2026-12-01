package e2e

import (
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// TestCFPClosesAtItsDate is I4's job in a browser: an organiser sets when the
// call for papers closes, saving the settings schedules the job, and the
// running server's job runner closes the call, which the dashboard shows.
// The date is a minute ago, so the job is due at once: the runner's wait
// ends at a job's date, not at its next poll.
func TestCFPClosesAtItsDate(t *testing.T) {
	a := start(t)
	ctx := browser(t)
	signIn(t, ctx, a)

	if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/"), chromedp.WaitVisible(`h1`)); err != nil {
		t.Fatal(err)
	}
	if s := text(t, ctx); !strings.Contains(s, "The call for papers is open.") {
		t.Fatalf("the call isn't open to begin with:\n%s", s)
	}

	if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/settings"), chromedp.WaitVisible(`input[name=cfp_closes_at]`)); err != nil {
		t.Fatal(err)
	}
	set(t, ctx, `input[name=cfp_closes_at]`, time.Now().UTC().Add(-time.Minute).Format("2006-01-02T15:04"))
	if err := chromedp.Do(ctx, chromedp.Click(`main form button[type=submit]`)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, `document.body.innerText.includes('The settings were saved')`)

	// The job runs in the server, so the dashboard changes without a restart.
	deadline := time.Now().Add(30 * time.Second)
	for {
		if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/"), chromedp.WaitVisible(`h1`)); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(text(t, ctx), "The call for papers is closed.") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the call for papers never closed:\n%s", text(t, ctx))
		}
		time.Sleep(time.Second)
	}
}
