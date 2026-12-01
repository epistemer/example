package admin

import (
	"net/http"

	"github.com/epistemer/ui/components"
	"github.com/epistemer/ui/tables"

	"github.com/epistemer/example/internal/admin/adminroutes"
	"github.com/epistemer/example/internal/models"
)

// The activity page (neozp roadmap I3, part C): what auth's Recorder and
// messages' Recorder wrote, newest first, searchable, filtered by source and
// by when. A refused or lost delivery shows here as a message row in state
// failed or lost, beside the sign-in that asked for it.
var ac = models.ActivityViewColumns

var ActivityTable = tables.New("activity", ac.ID,
	tables.Col(ac.At).Sortable().Filter(),
	tables.Col(ac.Source).Filter(),
	tables.Col(ac.Kind).Searchable().Sortable(),
	tables.Col(ac.Subject).Searchable(),
	tables.Col(ac.Method),
	tables.Col(ac.Reason),
	tables.Col(ac.Addr),
).
	Label(adminroutes.L10nActivity).
	RowLabel(ac.Kind).
	Sort(ac.At, tables.Desc)

var ActivityView = components.TableOf(ActivityTable)

//h:key activity
//h:method GET
//h:path /activity
//h:perm settings.manage
//h:view
//h:search
//h:desc Activity
func (h *H) Activity(w http.ResponseWriter, r *http.Request) error {
	st := ActivityTable.Bind(r)
	v := st.Rejected()
	if st.Valid() {
		rows, total, err := h.Store.ListActivityView(r.Context(), st)
		if err != nil {
			return err
		}
		v = st.Page(rows, total)
	}
	status := st.Answer(w, r)
	if tables.Targeted(r, ActivityTable) {
		return render(w, r, status, ActivityView.Page(v))
	}
	return h.page(w, r, status, adminroutes.L10nActivity, activityPage(ActivityView.Page(v)))
}
