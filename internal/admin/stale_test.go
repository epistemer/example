package admin

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/epistemer/auth"
)

// A route's //h:within window that has passed (auth.ErrStale) sends a person
// through the step-up and back to the page they were on (F52).
func TestStaleProofGoesThroughStepUp(t *testing.T) {
	h := &H{}
	for _, c := range []struct {
		name, method, current, referer, want string
	}{
		{"htmx", http.MethodDelete, "http://example.com/admin/events?page=2", "", "/admin/account/step-up?next=%2Fadmin%2Fevents%3Fpage%3D2"},
		{"a form post", http.MethodPost, "", "http://example.com/admin/account/security", "/admin/account/step-up?next=%2Fadmin%2Faccount%2Fsecurity"},
		{"a get", http.MethodGet, "", "", "/admin/account/step-up?next=%2Fadmin%2Ftranslations%2Fen"},
		{"nothing to go back to", http.MethodPost, "", "https://evil.example/x", "/admin/account/step-up?next=%2Fadmin%2F"},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := "/"
			if c.method == http.MethodGet {
				path = "/admin/translations/en"
			}
			r := httptest.NewRequest(c.method, path, nil)
			if c.current != "" {
				r.Header.Set("HX-Request", "true")
				r.Header.Set("HX-Current-URL", c.current)
			}
			if c.referer != "" {
				r.Header.Set("Referer", c.referer)
			}
			w := httptest.NewRecorder()
			if err := h.errorPage(w, r, http.StatusForbidden, auth.ErrStale); err != nil {
				t.Fatal(err)
			}
			loc := w.Header().Get("Location")
			if c.current != "" {
				loc = w.Header().Get("HX-Redirect")
			}
			if loc != c.want {
				t.Errorf("went to %q (status %d), want %q", loc, w.Code, c.want)
			}
		})
	}
}
