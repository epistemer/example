package admin

import (
	"os"
	"testing"

	"github.com/epistemer/ui/catalog/catalogtest"
)

func TestStories(t *testing.T) {
	css, err := os.ReadFile("assets/confab.css")
	if err != nil {
		t.Fatal(err)
	}
	catalogtest.Check(t, Stories(), catalogtest.CSS(string(css)), catalogtest.Prefix("ui-", "confab-"))
}
