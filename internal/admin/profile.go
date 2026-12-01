package admin

import (
	"net/http"

	"github.com/epistemer/i18n"
	"github.com/epistemer/models/listing"
	"github.com/epistemer/models/option"
	"github.com/epistemer/ui"
	"github.com/epistemer/ui/components"
	"github.com/epistemer/ui/tables"

	"github.com/epistemer/example/internal/admin/adminroutes"
	"github.com/epistemer/example/internal/ids"
	"github.com/epistemer/example/internal/models"
)

// A speaker's profile is a detail page with two tabs, each its own route: the
// overview (a detail list) and the talks (an embedded table). neozp roadmap
// I2's detail page, and what it found is in docs/findings.md.

var (
	L10nOverview    = i18n.Key("page.speakers.overview", "Overview")
	L10nProfileTabs = i18n.Key("page.speakers.tabs", "Speaker")
	L10nNoTalks     = i18n.Key("page.speakers.no_talks", "No talks yet.")
	L10nSpeakerTalk = i18n.Key("page.speakers.talks_of", "Talks")
)

// speakerScoped narrows a table's query to one speaker's rows: the table's
// search, filters, sort and page, and a filter the person can't remove.
type speakerScoped struct {
	listing.Source
	speaker int64
}

func (s speakerScoped) ListingQuery() listing.Query {
	q := s.Source.ListingQuery()
	q.Filters = append(q.Filters[:len(q.Filters):len(q.Filters)],
		listing.Filter{Column: "speaker_id", Op: listing.Eq, Value: s.speaker})
	return q
}

// SpeakerTalksTable is the talks tab's table: the talks table without the
// speaker, and without row actions (the talks page has them).
var SpeakerTalksTable = tables.New("speaker-talks", tc.ID,
	tables.Col(tc.Title).Searchable().Sortable().Link(func(t models.TalkView) ui.Link { return adminroutes.TalksEdit(ids.TalkID(t.ID)) }),
	tables.Col(tc.EventName).Sortable(),
	tables.Col(tc.State).Filter(),
	tables.Col(tc.Level).Filter(),
	tables.Col(tc.Format).Filter(),
	tables.Col(tc.StartsAt).Sortable().Filter(),
).
	Label(L10nSpeakerTalk).
	RowLabel(tc.Title).
	Sort(tc.StartsAt, tables.Asc)

var SpeakerTalksView = components.TableOf(SpeakerTalksTable).
	Cell(tc.State, statusBadge(func(t models.TalkView) option.SelectOption { return t.State }))

//h:key speakers.profile
//h:method GET
//h:path /speakers/{id}/profile
//h:search
//h:perm speakers.manage Manage speakers
//h:param id from speakers.search label Speaker number
//h:desc A speaker's profile
func (h *H) SpeakersProfile(w http.ResponseWriter, r *http.Request, id ids.SpeakerID) error {
	s, err := h.Store.Speaker(r.Context(), id)
	if err != nil {
		return err
	}
	return h.page(w, r, http.StatusOK, i18n.Static(s.Name), speakerProfilePage(s, "overview", nil))
}

//h:key speakers.talks
//h:method GET
//h:path /speakers/{id}/talks
//h:perm speakers.manage Manage speakers
//h:param id label Speaker number
//h:desc A speaker's talks
func (h *H) SpeakersTalks(w http.ResponseWriter, r *http.Request, id ids.SpeakerID) error {
	ctx := r.Context()
	s, err := h.Store.Speaker(ctx, id)
	if err != nil {
		return err
	}
	st := SpeakerTalksTable.Bind(r)
	v := st.Rejected()
	if st.Valid() {
		rows, total, err := h.Store.ListTalkView(ctx, speakerScoped{Source: st, speaker: s.ID})
		if err != nil {
			return err
		}
		v = st.Page(rows, total)
	}
	status := st.Answer(w, r)
	table := SpeakerTalksView.Page(v)
	if tables.Targeted(r, SpeakerTalksTable) {
		return render(w, r, status, table)
	}
	return h.page(w, r, status, i18n.Static(s.Name), speakerProfilePage(s, "talks", table))
}
