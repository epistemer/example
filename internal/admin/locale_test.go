package admin

import (
	"net/http/httptest"
	"testing"
)

func TestLocalReferer(t *testing.T) {
	for _, c := range []struct {
		ref, want string
		ok        bool
	}{
		{"", "", false},
		{"/admin/events?page=2", "/admin/events?page=2", true},
		{"https://confab.example/admin/talks", "/admin/talks", true},
		{"http://CONFAB.example/admin", "/admin", true},
		{"https://elsewhere.example/?h=confab.example", "", false},
		{"https://confab.example.elsewhere.example/admin", "", false},
		{"//elsewhere.example/admin", "", false},
		{"/\\elsewhere.example", "", false},
		{"javascript:alert(1)", "", false},
		{"https://user@confab.example/admin", "", false},
		{"ftp://confab.example/admin", "", false},
		{"https://confab.example", "", false},
	} {
		r := httptest.NewRequest("POST", "https://confab.example/locale", nil)
		r.Header.Set("Referer", c.ref)
		got, ok := localReferer(r)
		if got != c.want || ok != c.ok {
			t.Errorf("localReferer(%q) = %q, %v; want %q, %v", c.ref, got, ok, c.want, c.ok)
		}
	}
}
