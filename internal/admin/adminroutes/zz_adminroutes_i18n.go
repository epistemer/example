// Code generated from labels by github.com/epistemer/i18n. DO NOT EDIT.

package adminroutes

import "github.com/epistemer/i18n"

var (
	L10nActivity                = i18n.Key("route.activity", "Activity")
	L10nApiKeys                 = i18n.Key("route.api_keys", "API keys")
	L10nApiKeysCreate           = i18n.Key("route.api_keys.create", "Create an API key")
	L10nApiKeysRevoke           = i18n.Key("route.api_keys.revoke", "Revoke an API key")
	L10nApiKeysRevokeId         = i18n.Key("route_param.api_keys.revoke.id", "Key")
	L10nEvents                  = i18n.Key("route.events", "Events")
	L10nEventsNew               = i18n.Key("route.events.new", "New event")
	L10nEventsCreate            = i18n.Key("route.events.create", "Create an event")
	L10nEventsEdit              = i18n.Key("route.events.edit", "Edit an event")
	L10nEventsEditId            = i18n.Key("route_param.events.edit.id", "Event number")
	L10nEventsUpdate            = i18n.Key("route.events.update", "Save an event")
	L10nEventsUpdateId          = i18n.Key("route_param.events.update.id", "Event number")
	L10nEventsStatus            = i18n.Key("route.events.status", "Publish or archive an event")
	L10nEventsStatusId          = i18n.Key("route_param.events.status.id", "Event number")
	L10nEventsStatusStatus      = i18n.Key("route_param.events.status.status", "New status")
	L10nEventsDelete            = i18n.Key("route.events.delete", "Delete an event")
	L10nEventsDeleteId          = i18n.Key("route_param.events.delete.id", "Event number")
	L10nEventPage               = i18n.Key("route.event_page", "Event programme")
	L10nEventPageSlug           = i18n.Key("route_param.event_page.slug", "Event address")
	L10nEventsSearch            = i18n.Key("route.events.search", "Find an event")
	L10nGroups                  = i18n.Key("route.groups", "Groups")
	L10nGroupsCreate            = i18n.Key("route.groups.create", "Create a group")
	L10nGroupsShow              = i18n.Key("route.groups.show", "A group")
	L10nGroupsShowId            = i18n.Key("route_param.groups.show.id", "Group")
	L10nGroupsRename            = i18n.Key("route.groups.rename", "Rename a group")
	L10nGroupsRenameId          = i18n.Key("route_param.groups.rename.id", "Group")
	L10nGroupsPermissions       = i18n.Key("route.groups.permissions", "Set a group's permissions")
	L10nGroupsPermissionsId     = i18n.Key("route_param.groups.permissions.id", "Group")
	L10nGroupsDelete            = i18n.Key("route.groups.delete", "Delete an empty group")
	L10nGroupsDeleteId          = i18n.Key("route_param.groups.delete.id", "Group")
	L10nDashboard               = i18n.Key("route.dashboard", "Dashboard")
	L10nAccount                 = i18n.Key("route.account", "Your account")
	L10nFile                    = i18n.Key("route.file", "A stored file")
	L10nFileKey                 = i18n.Key("route_param.file.key", "File")
	L10nPaletteSearch           = i18n.Key("route.palette.search", "Search pages")
	L10nPaletteForm             = i18n.Key("route.palette.form", "Fill in a page's address")
	L10nPaletteFormKey          = i18n.Key("route_param.palette.form.key", "Page")
	L10nPaletteGo               = i18n.Key("route.palette.go", "Open a page")
	L10nPaletteGoKey            = i18n.Key("route_param.palette.go.key", "Page")
	L10nLocalesSearch           = i18n.Key("route.locales.search", "Find a language")
	L10nTranslations            = i18n.Key("route.translations", "Translations")
	L10nTranslationsLocale      = i18n.Key("route_param.translations.locale", "Language")
	L10nTranslationsPrune       = i18n.Key("route.translations.prune", "Remove the translations of keys the code no longer has")
	L10nTranslationsPruneLocale = i18n.Key("route_param.translations.prune.locale", "Language")
	L10nTranslationsEdit        = i18n.Key("route.translations.edit", "Edit a translation")
	L10nTranslationsEditLocale  = i18n.Key("route_param.translations.edit.locale", "Language")
	L10nTranslationsEditKey     = i18n.Key("route_param.translations.edit.key", "Key")
	L10nTranslationsSave        = i18n.Key("route.translations.save", "Save a translation")
	L10nTranslationsSaveLocale  = i18n.Key("route_param.translations.save.locale", "Language")
	L10nTranslationsSaveKey     = i18n.Key("route_param.translations.save.key", "Key")
	L10nTranslationsReset       = i18n.Key("route.translations.reset", "Drop a translation")
	L10nTranslationsResetLocale = i18n.Key("route_param.translations.reset.locale", "Language")
	L10nTranslationsResetKey    = i18n.Key("route_param.translations.reset.key", "Key")
	L10nLocale                  = i18n.Key("route.locale", "Change the language")
	L10nStaffInvite             = i18n.Key("route.staff.invite", "Invite staff")
	L10nStaffInviteSend         = i18n.Key("route.staff.invite_send", "Send a staff invitation")
	L10nSpeakersInvite          = i18n.Key("route.speakers.invite", "Invite a speaker to the portal")
	L10nSpeakersInviteId        = i18n.Key("route_param.speakers.invite.id", "Speaker number")
	L10nAccept                  = i18n.Key("route.accept", "Accept an invitation")
	L10nAcceptStart             = i18n.Key("route.accept.start", "Accept an invitation (the button)")
	L10nNewPassword             = i18n.Key("route.password", "Choose a password")
	L10nNewPasswordSet          = i18n.Key("route.password.set", "Set the password")
	L10nRecover                 = i18n.Key("route.recover", "Recover an account")
	L10nRecoverSend             = i18n.Key("route.recover.send", "Send a recovery link")
	L10nRecoverLink             = i18n.Key("route.recover.link", "Follow a recovery link")
	L10nRecoverFollow           = i18n.Key("route.recover.follow", "Follow a recovery link (the button)")
	L10nSpeakersProfile         = i18n.Key("route.speakers.profile", "A speaker's profile")
	L10nSpeakersProfileId       = i18n.Key("route_param.speakers.profile.id", "Speaker number")
	L10nSpeakersTalks           = i18n.Key("route.speakers.talks", "A speaker's talks")
	L10nSpeakersTalksId         = i18n.Key("route_param.speakers.talks.id", "Speaker number")
	L10nSignInPasskeyPage       = i18n.Key("route.sign_in.passkey_page", "Sign in with a passkey")
	L10nSignInPasskeyOptions    = i18n.Key("route.sign_in.passkey_options", "Options for a passkey sign-in")
	L10nSignInPasskey           = i18n.Key("route.sign_in.passkey", "Check a passkey")
	L10nSignInOIDC              = i18n.Key("route.sign_in.oidc", "Sign in with the identity provider")
	L10nSignInOIDCCallback      = i18n.Key("route.sign_in.oidc_callback", "The identity provider's redirect")
	L10nAccountSecurity         = i18n.Key("route.account.security", "Your second factors and linked sign-ins")
	L10nAccountPasskeyStart     = i18n.Key("route.account.passkey_start", "Start adding a passkey")
	L10nAccountPasskeyFinish    = i18n.Key("route.account.passkey_finish", "Store the new passkey")
	L10nAccountTOTPStart        = i18n.Key("route.account.totp_start", "Start adding an authenticator app")
	L10nAccountTOTPFinish       = i18n.Key("route.account.totp_finish", "Check the first authenticator code")
	L10nAccountFactorRemove     = i18n.Key("route.account.factor_remove", "Remove a second factor")
	L10nAccountFactorRemoveId   = i18n.Key("route_param.account.factor_remove.id", "Factor")
	L10nAccountPushKey          = i18n.Key("route.account.push_key", "The public key a browser subscribes with")
	L10nAccountPushSubscribe    = i18n.Key("route.account.push_subscribe", "Subscribe this browser to talk notifications")
	L10nAccountPushUnsubscribe  = i18n.Key("route.account.push_unsubscribe", "Stop talk notifications in this browser")
	L10nAccountDeviceForget     = i18n.Key("route.account.device_forget", "Forget a remembered browser")
	L10nAccountDeviceForgetId   = i18n.Key("route_param.account.device_forget.id", "Device")
	L10nAccountOIDCLink         = i18n.Key("route.account.oidc_link", "Link the identity provider to your account")
	L10nAccountOIDCUnlink       = i18n.Key("route.account.oidc_unlink", "Unlink a sign-in")
	L10nAccountOIDCUnlinkId     = i18n.Key("route_param.account.oidc_unlink.id", "Identity")
	L10nStepUp                  = i18n.Key("route.step_up", "Confirm it's you")
	L10nStepUpStart             = i18n.Key("route.step_up.start", "Start a step-up")
	L10nStepUpProof             = i18n.Key("route.step_up.proof", "Prove your second factor")
	L10nStepUpVerify            = i18n.Key("route.step_up.verify", "Check the code")
	L10nSettingsEdit            = i18n.Key("route.settings", "Settings")
	L10nSettingsGroup           = i18n.Key("route.settings.group", "A settings page")
	L10nSettingsGroupGroup      = i18n.Key("route_param.settings.group.group", "Settings page")
	L10nSettingsGroupSave       = i18n.Key("route.settings.group_save", "Save a settings page")
	L10nSettingsGroupSaveGroup  = i18n.Key("route_param.settings.group_save.group", "Settings page")
	L10nSignIn                  = i18n.Key("route.sign_in", "Sign in")
	L10nSignInPassword          = i18n.Key("route.sign_in.password", "Check a password")
	L10nSignInCode              = i18n.Key("route.sign_in.code", "Enter the emailed code")
	L10nSignInVerify            = i18n.Key("route.sign_in.verify", "Check the emailed code")
	L10nSignInRecovery          = i18n.Key("route.sign_in.recovery", "Sign in with a recovery code")
	L10nSignOut                 = i18n.Key("route.sign_out", "Sign out")
	L10nSpeakers                = i18n.Key("route.speakers", "Speakers")
	L10nSpeakersSearch          = i18n.Key("route.speakers.search", "Find a speaker")
	L10nSpeakersNew             = i18n.Key("route.speakers.new", "New speaker")
	L10nSpeakersCreate          = i18n.Key("route.speakers.create", "Create a speaker")
	L10nSpeakersEdit            = i18n.Key("route.speakers.edit", "Edit a speaker")
	L10nSpeakersEditId          = i18n.Key("route_param.speakers.edit.id", "Speaker number")
	L10nSpeakersUpdate          = i18n.Key("route.speakers.update", "Save a speaker")
	L10nSpeakersUpdateId        = i18n.Key("route_param.speakers.update.id", "Speaker number")
	L10nSpeakersDelete          = i18n.Key("route.speakers.delete", "Delete a speaker")
	L10nSpeakersDeleteId        = i18n.Key("route_param.speakers.delete.id", "Speaker number")
	L10nSpeakersImport          = i18n.Key("route.speakers.import", "Import speakers")
	L10nSpeakersImportPost      = i18n.Key("route.speakers.import_post", "Read an import")
	L10nStaffPending            = i18n.Key("route.staff.pending", "Pending invitations")
	L10nStaffReinvite           = i18n.Key("route.staff.reinvite", "Send an invitation again")
	L10nStaffReinviteId         = i18n.Key("route_param.staff.reinvite.id", "Staff member")
	L10nStaffRemove             = i18n.Key("route.staff.remove", "Withdraw an invitation")
	L10nStaffRemoveId           = i18n.Key("route_param.staff.remove.id", "Staff member")
	L10nTalks                   = i18n.Key("route.talks", "Talks")
	L10nTalksNew                = i18n.Key("route.talks.new", "New talk")
	L10nTalksCreate             = i18n.Key("route.talks.create", "Create a talk")
	L10nTalksEdit               = i18n.Key("route.talks.edit", "Edit a talk")
	L10nTalksEditId             = i18n.Key("route_param.talks.edit.id", "Talk number")
	L10nTalksUpdate             = i18n.Key("route.talks.update", "Save a talk")
	L10nTalksUpdateId           = i18n.Key("route_param.talks.update.id", "Talk number")
	L10nTalksReview             = i18n.Key("route.talks.review", "Accept, reject or schedule a talk")
	L10nTalksReviewId           = i18n.Key("route_param.talks.review.id", "Talk number")
	L10nTalksReviewState        = i18n.Key("route_param.talks.review.state", "New state")
	L10nTalksReviewMany         = i18n.Key("route.talks.review_many", "Accept or reject the chosen talks")
	L10nTalksReviewManyState    = i18n.Key("route_param.talks.review_many.state", "New state")
	L10nTalksMove               = i18n.Key("route.talks.move", "Change a talk's state")
	L10nTalksMoveId             = i18n.Key("route_param.talks.move.id", "Talk number")
	L10nTalksMovePut            = i18n.Key("route.talks.move_put", "Save a talk's state")
	L10nTalksMovePutId          = i18n.Key("route_param.talks.move_put.id", "Talk number")
	L10nTalksDelete             = i18n.Key("route.talks.delete", "Delete a talk")
	L10nTalksDeleteId           = i18n.Key("route_param.talks.delete.id", "Talk number")
)

// l10n holds every label that has a path.
var l10n = map[string]i18n.TKer{
	"route.activity":                        L10nActivity,
	"route.api_keys":                        L10nApiKeys,
	"route.api_keys.create":                 L10nApiKeysCreate,
	"route.api_keys.revoke":                 L10nApiKeysRevoke,
	"route_param.api_keys.revoke.id":        L10nApiKeysRevokeId,
	"route.events":                          L10nEvents,
	"route.events.new":                      L10nEventsNew,
	"route.events.create":                   L10nEventsCreate,
	"route.events.edit":                     L10nEventsEdit,
	"route_param.events.edit.id":            L10nEventsEditId,
	"route.events.update":                   L10nEventsUpdate,
	"route_param.events.update.id":          L10nEventsUpdateId,
	"route.events.status":                   L10nEventsStatus,
	"route_param.events.status.id":          L10nEventsStatusId,
	"route_param.events.status.status":      L10nEventsStatusStatus,
	"route.events.delete":                   L10nEventsDelete,
	"route_param.events.delete.id":          L10nEventsDeleteId,
	"route.event_page":                      L10nEventPage,
	"route_param.event_page.slug":           L10nEventPageSlug,
	"route.events.search":                   L10nEventsSearch,
	"route.groups":                          L10nGroups,
	"route.groups.create":                   L10nGroupsCreate,
	"route.groups.show":                     L10nGroupsShow,
	"route_param.groups.show.id":            L10nGroupsShowId,
	"route.groups.rename":                   L10nGroupsRename,
	"route_param.groups.rename.id":          L10nGroupsRenameId,
	"route.groups.permissions":              L10nGroupsPermissions,
	"route_param.groups.permissions.id":     L10nGroupsPermissionsId,
	"route.groups.delete":                   L10nGroupsDelete,
	"route_param.groups.delete.id":          L10nGroupsDeleteId,
	"route.dashboard":                       L10nDashboard,
	"route.account":                         L10nAccount,
	"route.file":                            L10nFile,
	"route_param.file.key":                  L10nFileKey,
	"route.palette.search":                  L10nPaletteSearch,
	"route.palette.form":                    L10nPaletteForm,
	"route_param.palette.form.key":          L10nPaletteFormKey,
	"route.palette.go":                      L10nPaletteGo,
	"route_param.palette.go.key":            L10nPaletteGoKey,
	"route.locales.search":                  L10nLocalesSearch,
	"route.translations":                    L10nTranslations,
	"route_param.translations.locale":       L10nTranslationsLocale,
	"route.translations.prune":              L10nTranslationsPrune,
	"route_param.translations.prune.locale": L10nTranslationsPruneLocale,
	"route.translations.edit":               L10nTranslationsEdit,
	"route_param.translations.edit.locale":  L10nTranslationsEditLocale,
	"route_param.translations.edit.key":     L10nTranslationsEditKey,
	"route.translations.save":               L10nTranslationsSave,
	"route_param.translations.save.locale":  L10nTranslationsSaveLocale,
	"route_param.translations.save.key":     L10nTranslationsSaveKey,
	"route.translations.reset":              L10nTranslationsReset,
	"route_param.translations.reset.locale": L10nTranslationsResetLocale,
	"route_param.translations.reset.key":    L10nTranslationsResetKey,
	"route.locale":                          L10nLocale,
	"route.staff.invite":                    L10nStaffInvite,
	"route.staff.invite_send":               L10nStaffInviteSend,
	"route.speakers.invite":                 L10nSpeakersInvite,
	"route_param.speakers.invite.id":        L10nSpeakersInviteId,
	"route.accept":                          L10nAccept,
	"route.accept.start":                    L10nAcceptStart,
	"route.password":                        L10nNewPassword,
	"route.password.set":                    L10nNewPasswordSet,
	"route.recover":                         L10nRecover,
	"route.recover.send":                    L10nRecoverSend,
	"route.recover.link":                    L10nRecoverLink,
	"route.recover.follow":                  L10nRecoverFollow,
	"route.speakers.profile":                L10nSpeakersProfile,
	"route_param.speakers.profile.id":       L10nSpeakersProfileId,
	"route.speakers.talks":                  L10nSpeakersTalks,
	"route_param.speakers.talks.id":         L10nSpeakersTalksId,
	"route.sign_in.passkey_page":            L10nSignInPasskeyPage,
	"route.sign_in.passkey_options":         L10nSignInPasskeyOptions,
	"route.sign_in.passkey":                 L10nSignInPasskey,
	"route.sign_in.oidc":                    L10nSignInOIDC,
	"route.sign_in.oidc_callback":           L10nSignInOIDCCallback,
	"route.account.security":                L10nAccountSecurity,
	"route.account.passkey_start":           L10nAccountPasskeyStart,
	"route.account.passkey_finish":          L10nAccountPasskeyFinish,
	"route.account.totp_start":              L10nAccountTOTPStart,
	"route.account.totp_finish":             L10nAccountTOTPFinish,
	"route.account.factor_remove":           L10nAccountFactorRemove,
	"route_param.account.factor_remove.id":  L10nAccountFactorRemoveId,
	"route.account.push_key":                L10nAccountPushKey,
	"route.account.push_subscribe":          L10nAccountPushSubscribe,
	"route.account.push_unsubscribe":        L10nAccountPushUnsubscribe,
	"route.account.device_forget":           L10nAccountDeviceForget,
	"route_param.account.device_forget.id":  L10nAccountDeviceForgetId,
	"route.account.oidc_link":               L10nAccountOIDCLink,
	"route.account.oidc_unlink":             L10nAccountOIDCUnlink,
	"route_param.account.oidc_unlink.id":    L10nAccountOIDCUnlinkId,
	"route.step_up":                         L10nStepUp,
	"route.step_up.start":                   L10nStepUpStart,
	"route.step_up.proof":                   L10nStepUpProof,
	"route.step_up.verify":                  L10nStepUpVerify,
	"route.settings":                        L10nSettingsEdit,
	"route.settings.group":                  L10nSettingsGroup,
	"route_param.settings.group.group":      L10nSettingsGroupGroup,
	"route.settings.group_save":             L10nSettingsGroupSave,
	"route_param.settings.group_save.group": L10nSettingsGroupSaveGroup,
	"route.sign_in":                         L10nSignIn,
	"route.sign_in.password":                L10nSignInPassword,
	"route.sign_in.code":                    L10nSignInCode,
	"route.sign_in.verify":                  L10nSignInVerify,
	"route.sign_in.recovery":                L10nSignInRecovery,
	"route.sign_out":                        L10nSignOut,
	"route.speakers":                        L10nSpeakers,
	"route.speakers.search":                 L10nSpeakersSearch,
	"route.speakers.new":                    L10nSpeakersNew,
	"route.speakers.create":                 L10nSpeakersCreate,
	"route.speakers.edit":                   L10nSpeakersEdit,
	"route_param.speakers.edit.id":          L10nSpeakersEditId,
	"route.speakers.update":                 L10nSpeakersUpdate,
	"route_param.speakers.update.id":        L10nSpeakersUpdateId,
	"route.speakers.delete":                 L10nSpeakersDelete,
	"route_param.speakers.delete.id":        L10nSpeakersDeleteId,
	"route.speakers.import":                 L10nSpeakersImport,
	"route.speakers.import_post":            L10nSpeakersImportPost,
	"route.staff.pending":                   L10nStaffPending,
	"route.staff.reinvite":                  L10nStaffReinvite,
	"route_param.staff.reinvite.id":         L10nStaffReinviteId,
	"route.staff.remove":                    L10nStaffRemove,
	"route_param.staff.remove.id":           L10nStaffRemoveId,
	"route.talks":                           L10nTalks,
	"route.talks.new":                       L10nTalksNew,
	"route.talks.create":                    L10nTalksCreate,
	"route.talks.edit":                      L10nTalksEdit,
	"route_param.talks.edit.id":             L10nTalksEditId,
	"route.talks.update":                    L10nTalksUpdate,
	"route_param.talks.update.id":           L10nTalksUpdateId,
	"route.talks.review":                    L10nTalksReview,
	"route_param.talks.review.id":           L10nTalksReviewId,
	"route_param.talks.review.state":        L10nTalksReviewState,
	"route.talks.review_many":               L10nTalksReviewMany,
	"route_param.talks.review_many.state":   L10nTalksReviewManyState,
	"route.talks.move":                      L10nTalksMove,
	"route_param.talks.move.id":             L10nTalksMoveId,
	"route.talks.move_put":                  L10nTalksMovePut,
	"route_param.talks.move_put.id":         L10nTalksMovePutId,
	"route.talks.delete":                    L10nTalksDelete,
	"route_param.talks.delete.id":           L10nTalksDeleteId,
}

// L10n returns the label at path, or nil when there is none.
func L10n(path string) i18n.TKer { return l10n[path] }
