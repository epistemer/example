package e2e

import (
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// pickPerms selects the permissions of the group page's multi-select.
func pickPerms(values ...string) string {
	js := `(() => { const s = document.querySelector('select[name=permissions]'); if (!s) return false;
		const want = ` + jsString(strings.Join(values, ",")) + `.split(',');
		for (const o of s.options) o.selected = want.includes(o.value);
		s.dispatchEvent(new Event('change', {bubbles: true})); return true; })()`
	return js
}

// TestGroups is neozp D16's groups page: an organiser makes a group, gives it a
// permission, renames it, sees it by its new name on the invite page, and
// removes it. Every change is a POST that asks for a fresh proof, which a
// window of five minutes lets through.
func TestGroups(t *testing.T) {
	a := start(t, "CONFAB_SECURITY_STEP_UP_WINDOW=5m")
	ctx := browser(t)
	signIn(t, ctx, a)

	t.Run("create it", func(t *testing.T) {
		if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/groups"), chromedp.WaitVisible(`input[name=name]`)); err != nil {
			t.Fatal(err)
		}
		set(t, ctx, `input[name=name]`, "Programme committee")
		if err := chromedp.Do(ctx, chromedp.Click(`form[action="/admin/groups"] button[type=submit]`)); err != nil {
			t.Fatal(err)
		}
		waitFor(t, ctx, `/^\/admin\/groups\/[^/]+$/.test(location.pathname)`)
		if s := text(t, ctx); !strings.Contains(s, "Programme committee") || !strings.Contains(s, "No members") {
			t.Fatalf("the new group's page:\n%s", s)
		}
	})

	t.Run("give it a permission", func(t *testing.T) {
		waitFor(t, ctx, `!!document.querySelector('select[name=permissions]')`)
		if ok, err := chromedp.Run(ctx, chromedp.Evaluate[bool](pickPerms("talks.review"))); err != nil || !ok {
			t.Fatalf("pick: %v %v", ok, err)
		}
		if err := chromedp.Do(ctx, chromedp.Click(`form[action$="/permissions"] button[type=submit]`)); err != nil {
			t.Fatal(err)
		}
		waitFor(t, ctx, `document.body.innerText.includes("The group's permissions were saved.")`)
		got, err := chromedp.Run(ctx, chromedp.Evaluate[string](`[...document.querySelector('select[name=permissions]').selectedOptions].map(o => o.value).join(',')`))
		if err != nil || got != "talks.review" {
			t.Fatalf("selected after saving: %q %v", got, err)
		}
	})

	t.Run("rename it, and the invite page uses the new name", func(t *testing.T) {
		set(t, ctx, `form[action$="/rename"] input[name=name]`, "Selection panel")
		if err := chromedp.Do(ctx, chromedp.Click(`form[action$="/rename"] button[type=submit]`)); err != nil {
			t.Fatal(err)
		}
		waitFor(t, ctx, `document.body.innerText.includes("The group was renamed.")`)
		if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/staff/invite"), chromedp.WaitVisible(`input[name=email]`)); err != nil {
			t.Fatal(err)
		}
		// A select's options are in the page's text, as the people see them.
		got, err := chromedp.Run(ctx, chromedp.Evaluate[string](`[...document.querySelectorAll('option, label')].map(e => e.textContent.trim()).join('|')`))
		if err != nil || !strings.Contains(got, "Selection panel") {
			t.Fatalf("the invite page's groups: %q %v", got, err)
		}
	})

	t.Run("a name that is taken is refused", func(t *testing.T) {
		if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/groups"), chromedp.WaitVisible(`input[name=name]`)); err != nil {
			t.Fatal(err)
		}
		set(t, ctx, `input[name=name]`, "reviewers") // the seed made "Reviewers"
		if err := chromedp.Do(ctx, chromedp.Click(`form[action="/admin/groups"] button[type=submit]`)); err != nil {
			t.Fatal(err)
		}
		waitFor(t, ctx, `document.body.innerText.includes("already exists")`)
	})

	t.Run("the speakers' group is the app's", func(t *testing.T) {
		got, err := chromedp.Run(ctx, chromedp.Evaluate[string](`(() => { const a = [...document.querySelectorAll('#groups a')].find(a => a.textContent.trim() === 'Speakers'); return a ? a.href : ''; })()`))
		if err != nil || got == "" {
			t.Skip("no speakers' group yet in this app's database")
		}
		if err := chromedp.Do(ctx, chromedp.Navigate(got), chromedp.WaitVisible(`.ui-alert`)); err != nil {
			t.Fatal(err)
		}
		if has, _ := chromedp.Run(ctx, chromedp.Evaluate[bool](`!!document.querySelector('form[action$="/rename"]')`)); has {
			t.Error("the speakers' group offers to be renamed")
		}
	})

	t.Run("delete it", func(t *testing.T) {
		if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/groups"), chromedp.WaitVisible(`#groups`)); err != nil {
			t.Fatal(err)
		}
		link, err := chromedp.Run(ctx, chromedp.Evaluate[string](`(() => { const a = [...document.querySelectorAll('#groups a')].find(a => a.textContent.trim() === 'Selection panel'); return a ? a.href : ''; })()`))
		if err != nil || link == "" {
			t.Fatalf("no Selection panel link: %q %v", link, err)
		}
		if err := chromedp.Do(ctx, chromedp.Navigate(link), chromedp.WaitVisible(`form[action$="/delete"] button`)); err != nil {
			t.Fatal(err)
		}
		if err := chromedp.Do(ctx, chromedp.Click(`form[action$="/delete"] button`)); err != nil {
			t.Fatal(err)
		}
		if err := chromedp.Do(ctx, chromedp.WaitVisible(`button[command=close][value=confirm]`), chromedp.Click(`button[command=close][value=confirm]`)); err != nil {
			t.Fatal(err)
		}
		waitFor(t, ctx, `location.pathname === '/admin/groups' && document.body.innerText.includes("The group was deleted.")`)
		if s := text(t, ctx); strings.Contains(s, "Selection panel") {
			t.Errorf("the deleted group is still listed:\n%s", s)
		}
	})
}
