// Code generated from labels by github.com/epistemer/i18n. DO NOT EDIT.

package portalroutes

import "github.com/epistemer/i18n"

var (
	L10nMy           = i18n.Key("route.my", "My talks")
	L10nMyTalk       = i18n.Key("route.my.talk", "Edit my talk")
	L10nMyTalkId     = i18n.Key("route_param.my.talk.id", "Talk number")
	L10nMyTalkSave   = i18n.Key("route.my.talk_save", "Save my talk")
	L10nMyTalkSaveId = i18n.Key("route_param.my.talk_save.id", "Talk number")
)

// l10n holds every label that has a path.
var l10n = map[string]i18n.TKer{
	"route.my":                    L10nMy,
	"route.my.talk":               L10nMyTalk,
	"route_param.my.talk.id":      L10nMyTalkId,
	"route.my.talk_save":          L10nMyTalkSave,
	"route_param.my.talk_save.id": L10nMyTalkSaveId,
}

// L10n returns the label at path, or nil when there is none.
func L10n(path string) i18n.TKer { return l10n[path] }
