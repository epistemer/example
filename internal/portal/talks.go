package portal

import (
	"net/http"
	"time"

	"github.com/epistemer/errors"
	"github.com/epistemer/i18n"
	"github.com/epistemer/ui/components"
	"github.com/epistemer/ui/forms"
	"github.com/epistemer/ui/forms/rule"

	"github.com/epistemer/example/internal/admin"
	"github.com/epistemer/example/internal/confab"
	"github.com/epistemer/example/internal/ids"
	"github.com/epistemer/example/internal/models"
	"github.com/epistemer/example/internal/portal/portalroutes"
)

var (
	L10nBrand      = i18n.Key("portal.brand", "Confab for speakers")
	L10nMyTalks    = i18n.Key("portal.my_talks", "My talks")
	L10nNoTalks    = i18n.Key("portal.no_talks", "You haven't submitted a talk yet: the organisers add them for now.")
	L10nTalkSaved  = i18n.Key("portal.saved", "Your talk was saved.")
	L10nEdit       = i18n.Key("portal.edit", "Edit")
	L10nSave       = i18n.Key("portal.save", "Save")
	L10nLocked     = i18n.Key("portal.locked", "The committee has decided on this talk. Ask the organisers to change it.")
	L10nSignOut    = i18n.Key("portal.sign_out", "Sign out")
	L10nErrorTitle = i18n.Key("portal.error.title", "Something stopped this page")
	L10nErrorState = i18n.Key("portal.error.status", "Error %d")
	L10nBack       = i18n.Key("portal.error.back", "Back to my talks")
	L10nDuration   = i18n.Key("portal.duration", "Duration (minutes)")
	L10nTopicsHelp = i18n.Key("portal.topics_help", "Up to three.")
)

// TalkForm is what a speaker changes of their own talk. The event, the
// format, the time and the slides stay with the organisers.
type TalkForm struct {
	*forms.Form
	Title    *forms.Field[string]
	Abstract *forms.Field[string]
	Level    *forms.Field[models.TalkLevel]
	Topics   *forms.Field[[]models.TalkTopic]
	Duration *forms.Field[time.Duration]
}

func NewTalkForm() *TalkForm {
	f := &TalkForm{Form: forms.New()}
	f.Title = f.Text("title").Label(models.L10nTalk_Title).Required().Is(rule.MinLen(5), rule.MaxLen(150))
	f.Abstract = f.Text("abstract").Hint(forms.KindMultiline).Label(models.L10nTalk_Abstract).Required().
		Is(rule.MinLen(50), rule.MaxLen(3000))
	f.Level = f.Enum("level", models.AllTalkLevelValues()).Label(models.L10nTalk_Level).Required()
	f.Topics = f.Texts("topics").Label(models.L10nTalk_Topics).Help(L10nTopicsHelp).
		Options(models.AllTalkTopicOptions()...).Is(rule.MinItems[string](1), rule.MaxItems[string](3)).As(admin.Topics)
	f.Duration = f.Int("duration").Label(L10nDuration).Required().Is(rule.Between(5, 240)).As(admin.Minutes)
	return f
}

func (f *TalkForm) Fill(t models.Talk) {
	f.Title.Set(t.Title)
	f.Abstract.Set(t.Abstract)
	f.Level.Set(t.Level)
	f.Topics.Set(t.Topics)
	f.Duration.Set(time.Duration(t.DurationMinutes) * time.Minute)
}

func (f *TalkForm) Edit() confab.OwnTalkEdit {
	return confab.OwnTalkEdit{
		Title: f.Title.Value(), Abstract: f.Abstract.Value(), Level: f.Level.Value(),
		Topics: f.Topics.Value(), Duration: f.Duration.Value(),
	}
}

//h:key my
//h:method GET
//h:path /
//h:perm portal.talks Edit your own talks
//h:desc My talks
func (h *H) My(w http.ResponseWriter, r *http.Request) error {
	sp, err := speaker(r.Context())
	if err != nil {
		return err
	}
	talks, err := h.Store.SpeakerTalks(r.Context(), sp)
	if err != nil {
		return err
	}
	return h.page(w, r, http.StatusOK, L10nMyTalks, myPage(talks))
}

//h:key my.talk
//h:method GET
//h:path /talks/{id}
//h:perm portal.talks
//h:param id label Talk number
//h:desc Edit my talk
func (h *H) MyTalk(w http.ResponseWriter, r *http.Request, id ids.TalkID) error {
	sp, err := speaker(r.Context())
	if err != nil {
		return err
	}
	t, err := h.Store.SpeakerTalk(r.Context(), sp, id)
	if err != nil {
		return err
	}
	f := NewTalkForm()
	f.Fill(t)
	return h.page(w, r, http.StatusOK, i18n.Static(t.Title), talkPage(f, id, t.State))
}

//h:key my.talk_save
//h:method POST
//h:path /talks/{id}
//h:perm portal.talks
//h:param id label Talk number
//h:desc Save my talk
func (h *H) MyTalkSave(w http.ResponseWriter, r *http.Request, id ids.TalkID) error {
	ctx := r.Context()
	sp, err := speaker(ctx)
	if err != nil {
		return err
	}
	t, err := h.Store.SpeakerTalk(ctx, sp, id)
	if err != nil {
		return err
	}
	f := NewTalkForm()
	if !f.Submit(ctx, r) {
		return h.page(w, r, http.StatusUnprocessableEntity, i18n.Static(t.Title), talkPage(f, id, t.State))
	}
	if err := h.Store.EditOwnTalk(ctx, h.Rules, sp, id, f.Edit()); err != nil {
		switch {
		case errors.Is(err, confab.ErrNotFound), errors.Is(err, confab.ErrNotSaved):
			// Gone since the read, or a store failure: a 404 or a 500, not a
			// form error.
			return err
		case errors.Is(err, confab.ErrTalkLocked):
			t.State = models.TalkStateAccepted // locked: show the page as a locked one
			if cur, e := h.Store.SpeakerTalk(ctx, sp, id); e == nil {
				t = cur
			}
		}
		f.Form.Fail(err)
		return h.page(w, r, http.StatusUnprocessableEntity, i18n.Static(t.Title), talkPage(f, id, t.State))
	}
	return components.Reply(w, r).Toast(L10nTalkSaved).Go(portalroutes.MyTalk(id))
}
