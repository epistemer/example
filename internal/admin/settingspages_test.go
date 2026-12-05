package admin

import (
	"testing"

	"github.com/epistemer/cfgx/store"
	"github.com/epistemer/ui/forms/formstest"
)

func key(path, kind, value string, enum ...string) store.Setting {
	return store.Setting{
		KeyInfo: store.KeyInfo{Key: path, Type: kind, Mutable: true, Enum: enum},
		Value:   value,
	}
}

// dateTimeKey is a text key that holds a time, as cfgx v0.5.0 reports one
// (KeyInfo.Format, A19).
func dateTimeKey(path, value string) store.Setting {
	k := key(path, "text", value)
	k.Format = store.FormatDateTime
	return k
}

// A page of every kind of key, one nested group deep.
func pageOfEveryKind() settingsGroup {
	return settingsGroup{Name: "demo", Label: labelOf("demo"), Keys: []store.Setting{
		key("demo.closed", "bool", "false"),
		key("demo.max", "int", "3"),
		dateTimeKey("demo.at", "2027-04-01T10:00:00Z"),
		key("demo.level", "string", "beginner", "beginner", "advanced"),
		key("demo.length", "duration", "30m0s"),
		key("demo.name", "string", "Confab"),
		key("demo.email.from.name", "string", "Ada"),
		key("demo.email.reply", "string", ""),
	}}
}

// Every key of a page has a field with a label, nested groups included.
func TestSettingsFormIsLabelled(t *testing.T) {
	f := newSettingsForm(pageOfEveryKind())
	formstest.AssertLabelled(t, f.Form)
	if len(f.fields) != 8 {
		t.Errorf("%d fields for 8 keys", len(f.fields))
	}
}

// A page filled from the current values writes nothing back: only a change
// is written, so saving a page doesn't pin the settings it didn't touch.
func TestSettingsFormWritesOnlyWhatChanged(t *testing.T) {
	g := pageOfEveryKind()
	f := newSettingsForm(g)
	f.fill()
	if ch := f.changed(); len(ch) != 0 {
		t.Fatalf("an untouched page changed %v", ch)
	}
	f.fields["demo.max"].setText("5")
	f.fields["demo.closed"].setText("true")
	f.fields["demo.email.from.name"].setText("Grace")
	f.fields["demo.at"].setText("")
	ch := f.changed()
	want := map[string]string{"demo.max": "5", "demo.closed": "true", "demo.email.from.name": "Grace", "demo.at": ""}
	if len(ch) != len(want) {
		t.Fatalf("changed = %v, want %v", ch, want)
	}
	for k, v := range want {
		if ch[k] != v {
			t.Errorf("%s = %q, want %q", k, ch[k], v)
		}
	}
}

func TestReadableEnumValues(t *testing.T) {
	for in, want := range map[string]string{"beginner": "Beginner", "in_review": "In review", "": ""} {
		if got := readable(in); got != want {
			t.Errorf("readable(%q) = %q, want %q", in, got, want)
		}
	}
}
