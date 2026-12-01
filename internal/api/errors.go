package api

import (
	"time"

	"github.com/epistemer/errors"
)

// ErrKeyRateLimited refuses a client that presented too many wrong API keys
// (kind RateLimited: a 429). Its argument is the seconds to wait.
var ErrKeyRateLimited = errors.Key1[int]("errors.api.key_rate_limited", "too many wrong API keys: try again in %d seconds", errors.RateLimited)

// retryAfter rounds a wait up to whole seconds, at least one.
func retryAfter(d time.Duration) int {
	if d < time.Second {
		return 1
	}
	return int((d + time.Second - 1) / time.Second)
}

var (
	ErrSignInBody = errors.Key("errors.api.sign_in_body", "send a login and a password, or a flow and a code", errors.Invalid)
	ErrNoFile     = errors.Key("errors.api.no_file", "the request has no part named file", errors.Invalid)
)
