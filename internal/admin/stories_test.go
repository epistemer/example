package admin

import (
	"context"
	"os"
	"testing"

	"github.com/epistemer/i18n"
	"github.com/epistemer/i18n/i18ntest"
	"github.com/epistemer/ui/catalog/catalogtest"
)

func TestStories(t *testing.T) {
	// A translator with English and Arabic gives the language-reading stories a
	// context to render in (ui A14).
	tr := i18ntest.New(t, i18n.Locale{Code: "en", NativeName: "English"})
	if err := tr.CreateLocale(i18n.Locale{Code: "ar", NativeName: "العربية", RTL: true}); err != nil {
		t.Fatal(err)
	}
	in := func(ctx context.Context, code string) context.Context { return i18ntest.Context(t, tr, code) }
	css, err := os.ReadFile("assets/confab.css")
	if err != nil {
		t.Fatal(err)
	}
	catalogtest.Check(t, Stories(in), catalogtest.CSS(string(css)), catalogtest.Prefix("ui-", "confab-"))
}
