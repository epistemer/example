package e2e

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// TestOrganiserFlow is neozp roadmap I2's browser test: an organiser signs
// in (password and emailed code), creates an event, publishes it from the
// list, and reviews a talk. The publish and review are htmx requests: a
// PATCH and a POST that swap one row and raise a toast.
func TestOrganiserFlow(t *testing.T) {
	a := start(t)
	ctx := browser(t)

	t.Run("sign in", func(t *testing.T) {
		signIn(t, ctx, a)
		waitFor(t, ctx, `document.title === 'Dashboard'`)
	})

	t.Run("create an event", func(t *testing.T) {
		if err := chromedp.Do(ctx,
			chromedp.Navigate(a.URL+"/admin/events/new"),
			chromedp.WaitVisible(`input[name=name]`),
		); err != nil {
			t.Fatal(err)
		}
		set(t, ctx, `input[name=name]`, "E2E Conf")
		set(t, ctx, `input[name=slug]`, "e2e-conf")
		set(t, ctx, `textarea[name=summary]`, "Made by the browser test.")
		set(t, ctx, `select[name=status]`, "draft")
		set(t, ctx, `input[name=starts_on]`, "2027-05-10")
		set(t, ctx, `input[name=ends_on]`, "2027-05-11")
		set(t, ctx, `input[name=capacity]`, "120")
		// An online event takes no venue: the script disables its fields.
		if err := chromedp.Do(ctx, chromedp.Click(`input[name=online]`)); err != nil {
			t.Fatal(err)
		}
		set(t, ctx, `input[name="tiers[0].price"]`, "49.00")
		set(t, ctx, `input[name="tiers[0].quantity"]`, "100")
		if err := chromedp.Do(ctx, chromedp.Click(`main form button[type=submit]`)); err != nil {
			t.Fatal(err)
		}
		waitFor(t, ctx, `location.pathname.endsWith('/edit')`)
		if s := text(t, ctx); !strings.Contains(s, "The event was created.") {
			t.Fatalf("no toast after creating the event:\n%s", s)
		}
	})

	t.Run("publish it from the list", func(t *testing.T) {
		if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/events"), chromedp.WaitVisible(`a.ui-link[href$="/edit"]`)); err != nil {
			t.Fatal(err)
		}
		row := eventRow(t, ctx, "E2E Conf")
		if got := rowText(ctx, row); !strings.Contains(got, "Draft") {
			t.Fatalf("a new event isn't a draft: %q", got)
		}
		rowAction(t, ctx, row, "Publish")
		waitFor(t, ctx, `document.body.innerText.includes('The event was published.')`)
		deadline := time.Now().Add(10 * time.Second)
		for !strings.Contains(rowText(ctx, row), "Published") {
			if time.Now().After(deadline) {
				t.Fatalf("the row didn't change: %q", rowText(ctx, row))
			}
			time.Sleep(150 * time.Millisecond)
		}
		// The public page answers without signing in.
		resp, err := http.Get(a.URL + "/admin/e/e2e-conf")
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("the public page answered %s", resp.Status)
		}
	})

	t.Run("review a talk", func(t *testing.T) {
		if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/talks"), chromedp.WaitVisible(`a.ui-link[href^="/admin/talks/"]`)); err != nil {
			t.Fatal(err)
		}
		row := talkRow(t, ctx, "On call without tears")
		if got := rowText(ctx, row); !strings.Contains(got, "Submitted") {
			t.Fatalf("the seeded talk isn't submitted: %q", got)
		}
		rowAction(t, ctx, row, "Accept")
		deadline := time.Now().Add(10 * time.Second)
		for !strings.Contains(rowText(ctx, row), "Accepted") {
			if time.Now().After(deadline) {
				t.Fatalf("the row didn't change: %q", rowText(ctx, row))
			}
			time.Sleep(150 * time.Millisecond)
		}
	})
}
