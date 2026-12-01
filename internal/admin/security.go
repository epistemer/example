package admin

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/oidc"
	"github.com/epistemer/auth/passkey"
	"github.com/epistemer/errors"
	"github.com/epistemer/handlers"
	"github.com/epistemer/handlers/middleware"
	"github.com/epistemer/i18n"
	"github.com/epistemer/ui"
	"github.com/epistemer/ui/forms"
	"github.com/epistemer/ui/forms/rule"

	"github.com/epistemer/example/internal/admin/adminroutes"
	"github.com/epistemer/example/internal/confab"
	"github.com/epistemer/example/internal/portal/portalroutes"
)

// The account's security page and the second proofs of I3 part B: passkeys,
// an authenticator app (TOTP), a provider's identity, and a step-up before
// a dangerous action. Every route is a POST when it changes anything (neozp
// D9), and the one GET that finishes a sign-in is the provider's callback
// (neozp D10).

var (
	L10nSecurity        = i18n.Key("page.security.title", "Security")
	L10nFactors         = i18n.Key("page.security.factors", "Second factors")
	L10nNoFactors       = i18n.Key("page.security.no_factors", "No second factor yet: sign-in asks for an emailed code.")
	L10nAddPasskey      = i18n.Key("page.security.add_passkey", "Add a passkey")
	L10nPasskeyLabel    = i18n.Key("page.security.passkey_label", "Name for this passkey")
	L10nAddTOTP         = i18n.Key("page.security.add_totp", "Add an authenticator app")
	L10nRemove          = i18n.Key("page.security.remove", "Remove")
	L10nIdentities      = i18n.Key("page.security.identities", "Linked sign-ins")
	L10nNoIdentities    = i18n.Key("page.security.no_identities", "No identity provider is linked.")
	L10nLink            = i18n.Key("page.security.link", "Link %s")
	L10nUnlink          = i18n.Key("page.security.unlink", "Unlink")
	L10nSignInPasskey   = i18n.Key("page.sign_in.passkey", "Sign in with a passkey")
	L10nSignInIdP       = i18n.Key("page.sign_in.idp", "Sign in with %s")
	L10nUsePasskey      = i18n.Key("page.sign_in.use_passkey", "Use your passkey")
	L10nPasskeyAsk      = i18n.Key("page.sign_in.passkey_ask", "Confirm it's you with a passkey.")
	L10nTOTPHelp        = i18n.Key("page.sign_in.totp_help", "Enter the code your authenticator app shows.")
	L10nTOTPSecret      = i18n.Key("page.security.totp_secret", "Add this key to your authenticator app, then enter the code it shows.")
	L10nRecovery        = i18n.Key("page.security.recovery", "Recovery codes")
	L10nRecoveryHelp    = i18n.Key("page.security.recovery_help", "Keep these somewhere safe: each works once, and they're shown only now.")
	L10nDone            = i18n.Key("page.security.done", "Done")
	L10nPush            = i18n.Key("page.security.push", "Notifications")
	L10nPushHelp        = i18n.Key("page.security.push_help", "Get a notification in this browser when a talk is submitted.")
	L10nPushToggle      = i18n.Key("page.security.push_toggle", "Turn notifications on or off in this browser")
	L10nPushOn          = i18n.Key("page.security.push_on", "Notifications are on in this browser.")
	L10nPushOff         = i18n.Key("page.security.push_off", "Notifications are off in this browser.")
	L10nPushDenied      = i18n.Key("page.security.push_denied", "The browser didn't allow notifications.")
	L10nDevices         = i18n.Key("page.security.devices", "Remembered browsers")
	L10nNoDevices       = i18n.Key("page.security.no_devices", "No browser is remembered: every sign-in asks for a second proof.")
	L10nDeviceUsed      = i18n.Key("page.security.device_used", "Last used")
	L10nDeviceUntil     = i18n.Key("page.security.device_until", "Remembered until")
	L10nForget          = i18n.Key("page.security.forget", "Forget")
	L10nDeviceForgotten = i18n.Key("page.security.device_forgotten", "The browser was forgotten.")
	L10nStepUp          = i18n.Key("page.step_up.title", "Confirm it's you")
	L10nStepUpHelp      = i18n.Key("page.step_up.help", "This needs a recent proof of your second factor.")
	L10nStepUpGo        = i18n.Key("page.step_up.go", "Continue")
	L10nFactorAdded     = i18n.Key("page.security.factor_added", "The second factor was added.")
	L10nFactorGone      = i18n.Key("page.security.factor_removed", "The second factor was removed.")
	L10nLinked          = i18n.Key("page.security.linked", "The sign-in was linked.")
	L10nUnlinked        = i18n.Key("page.security.unlinked", "The sign-in was unlinked.")

	ErrNoIdentity = errors.Key("errors.confab.no_identity", "no account is linked to that sign-in", errors.NotFound)
)

// provider is the OpenID Connect method's name, oidc_<provider>.
func (h *H) provider() string { return h.Settings.AuthOIDCProvider() }

func (h *H) method() string { return "oidc_" + h.provider() }

// reply writes a JSON answer.
func reply(w http.ResponseWriter, v any) error {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	return json.NewEncoder(w).Encode(v)
}

// credential reads the credential a page posted: refused past 64 KiB before
// it can use the flow's challenge (auth's skill).
func credential(r *http.Request) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<10+1))
	if err != nil {
		return nil, err
	}
	if len(body) > 64<<10 {
		return nil, handlers.ErrTooLarge
	}
	return body, nil
}

// flowOf is the flow cookie's token if its flow is for one of purposes: an
// enrollment's answer posted to the sign-in route would finish the wrong
// flow.
func (h *H) flowOf(r *http.Request, purposes ...auth.Purpose) (string, auth.Flow, error) {
	token, ok := auth.FlowToken(r.Context())
	if !ok {
		return "", auth.Flow{}, auth.ErrFlowExpired
	}
	f, err := h.Auth.Flow(r.Context(), token)
	if err != nil {
		return "", auth.Flow{}, err
	}
	if !slices.Contains(purposes, f.Purpose) {
		return "", auth.Flow{}, auth.ErrMethodUnavailable
	}
	return token, f, nil
}

// afterFirst takes a flow that has its first proof to the second, or ends
// it: a passkey page when the user holds a passkey, an authenticator code
// when they hold an app, else the emailed code. It answers the next URL.
func (h *H) afterFirst(w http.ResponseWriter, r *http.Request, f auth.Flow) (string, error) {
	ctx := r.Context()
	if f.Verified || f.Ready && !slices.Contains(f.Offers, auth.MethodEmailCode) &&
		!slices.Contains(f.Offers, auth.MethodPasskey) && !slices.Contains(f.Offers, auth.MethodTOTP) {
		return h.finishURL(w, r, f.Token, false)
	}
	switch {
	case slices.Contains(f.Offers, auth.MethodPasskey):
		f.Write(w)
		return adminroutes.SignInPasskeyPage().URL(), nil
	case slices.Contains(f.Offers, auth.MethodTOTP):
		f.Write(w)
		return adminroutes.SignInCode().URL(), nil
	case slices.Contains(f.Offers, auth.MethodEmailCode):
		if _, err := h.Auth.Challenge(ctx, f.Token, auth.MethodEmailCode); err != nil {
			return "", err
		}
		f.Write(w)
		return adminroutes.SignInCode().URL(), nil
	}
	return h.finishURL(w, r, f.Token, false)
}

// finishURL ends a sign-in flow and answers where the person goes.
func (h *H) finishURL(w http.ResponseWriter, r *http.Request, token string, remember bool) (string, error) {
	var opts []auth.FinishOption
	if remember {
		opts = append(opts, auth.RememberDevice(L10nDeviceName.T(r.Context())))
	}
	res, err := h.Auth.Finish(r.Context(), token, opts...)
	if err != nil {
		return "", err
	}
	res.Write(w)
	// A speaker's home is the portal; the admin's dashboard would refuse them.
	return h.home(res.Session.User), nil
}

func (h *H) home(user auth.UserID) string {
	if _, ok := confab.SpeakerOf(user); ok {
		return portalroutes.My().URL()
	}
	return adminroutes.Dashboard().URL()
}

// ---- sign in: passkey ----

//h:key sign_in.passkey_page
//h:method GET
//h:path /sign-in/passkey
//h:auth public
//h:desc Sign in with a passkey
func (h *H) SignInPasskeyPage(w http.ResponseWriter, r *http.Request) error {
	if _, ok := auth.FlowToken(r.Context()); !ok {
		return middleware.Redirect(w, r, adminroutes.SignIn())
	}
	return render(w, r, http.StatusOK, authPage(r, L10nUsePasskey, passkeyProve(
		L10nPasskeyAsk, adminroutes.SignInPasskeyOptions().URL(), adminroutes.SignInPasskey().URL())))
}

//h:key sign_in.passkey_options
//h:method POST
//h:path /sign-in/passkey/options
//h:auth public
//h:desc Options for a passkey sign-in
func (h *H) SignInPasskeyOptions(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	var f auth.Flow
	// A flow in the cookie asks for its second proof (a sign-in or a
	// step-up); without one, or on request, a passkey signs in alone.
	if token, ok := auth.FlowToken(ctx); ok && r.URL.Query().Get("fresh") == "" {
		cur, err := h.Auth.Flow(ctx, token)
		if err != nil {
			return err
		}
		f = cur
	} else {
		var err error
		if f, err = h.Auth.SignInWithout(ctx, auth.Cookie()); err != nil {
			return err
		}
	}
	ch, err := h.Auth.Challenge(ctx, f.Token, auth.MethodPasskey)
	if err != nil {
		return err
	}
	f.Write(w)
	return reply(w, map[string]any{"options": ch.Options})
}

//h:key sign_in.passkey
//h:method POST
//h:path /sign-in/passkey
//h:auth public
//h:desc Check a passkey
func (h *H) SignInPasskey(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	token, flow, err := h.flowOf(r, auth.PurposeSignIn, auth.PurposeStepUp)
	if err != nil {
		return err
	}
	body, err := credential(r)
	if err != nil {
		return err
	}
	f, err := h.Auth.Prove(ctx, token, passkey.Response(body))
	if err != nil {
		return err
	}
	next := h.nextAfterProof(r, flow.Purpose)
	if flow.Purpose == auth.PurposeStepUp {
		res, err := h.Auth.Finish(ctx, f.Token)
		if err != nil {
			return err
		}
		res.Write(w)
		return reply(w, map[string]any{"next": next})
	}
	to, err := h.afterFirst(w, r, f)
	if err != nil {
		return err
	}
	return reply(w, map[string]any{"next": to})
}

// nextAfterProof is where a step-up goes back to: a local path the page
// carried, else the dashboard.
func (h *H) nextAfterProof(r *http.Request, p auth.Purpose) string {
	if p != auth.PurposeStepUp {
		return ""
	}
	if n := r.URL.Query().Get("next"); localPath(n) {
		return n
	}
	return adminroutes.Dashboard().URL()
}

// localPath is a path of this site: one leading slash, nothing that could
// be read as another host.
func localPath(s string) bool {
	return strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//") && !strings.ContainsAny(s, "\\\r\n\t ")
}

// ---- sign in: provider ----

//h:key sign_in.oidc
//h:method POST
//h:path /sign-in/oidc
//h:auth public
//h:desc Sign in with the identity provider
func (h *H) SignInOIDC(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	f, err := h.Auth.SignInWithout(ctx, auth.Cookie())
	if err != nil {
		return err
	}
	return h.toProvider(w, r, f)
}

func (h *H) toProvider(w http.ResponseWriter, r *http.Request, f auth.Flow) error {
	ch, err := h.Auth.Challenge(r.Context(), f.Token, h.method())
	if err != nil {
		return err
	}
	f.Write(w)
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, ch.Options.(string), http.StatusSeeOther)
	return nil
}

//h:key sign_in.oidc_callback
//h:method GET
//h:path /sign-in/oidc/callback
//h:auth public
//h:desc The identity provider's redirect
func (h *H) SignInOIDCCallback(w http.ResponseWriter, r *http.Request) error {
	// neozp D10's one exception: the protocol finishes on this GET, so
	// nothing it answers may be cached or leak the code in a Referer.
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	ctx := r.Context()
	token, flow, err := h.flowOf(r, auth.PurposeSignIn, auth.PurposeEnroll)
	if err != nil {
		return err
	}
	f, err := h.Auth.Prove(ctx, token, oidc.Callback(h.provider(), r.URL.Query()))
	if err != nil {
		return err
	}
	if flow.Purpose == auth.PurposeEnroll {
		// The enrolment's cookie alone isn't the account's holder: someone
		// signed in on this browser must still be there to take the link.
		if _, ok := auth.From(ctx); !ok {
			return auth.ErrNoSession
		}
		res, err := h.Auth.Finish(ctx, f.Token)
		if err != nil {
			return err
		}
		res.Write(w)
		return middleware.Redirect(w, r, adminroutes.AccountSecurity())
	}
	if f.Unlinked != nil {
		// Confab is a back office: an identity no staff member linked
		// signs no one in, and creates no user.
		return ErrNoIdentity
	}
	to, err := h.afterFirst(w, r, f)
	if err != nil {
		return err
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
	return nil
}

// ---- the account's security page ----

//h:key account.security
//h:method GET
//h:path /account/security
//h:auth session
//h:desc Your second factors and linked sign-ins
func (h *H) AccountSecurity(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	sess, _ := auth.From(ctx)
	factors, err := h.Auth.Factors(ctx, sess.User)
	if err != nil {
		return err
	}
	ids, err := h.Auth.Identities(ctx, sess.User)
	if err != nil {
		return err
	}
	devices, err := h.Auth.Devices(ctx, sess.User)
	if err != nil {
		return err
	}
	return h.page(w, r, http.StatusOK, L10nSecurity, securityPage(factors, ids, h.provider(), devices))
}

//h:key account.passkey_start
//h:method POST
//h:path /account/passkey
//h:auth session
//h:desc Start adding a passkey
func (h *H) AccountPasskeyStart(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	sess, _ := auth.From(ctx)
	// A new factor can answer a step-up, so adding one needs a fresh proof
	// as much as removing one does. The page's script follows "stale".
	if err := h.Auth.Check(ctx, h.fresh()); errors.Is(err, auth.ErrStale) {
		return reply(w, map[string]any{"stale": true, "next": stepUpURL(adminroutes.AccountSecurity().URL())})
	} else if err != nil {
		return err
	}
	f, err := h.Auth.Enroll(ctx, sess, auth.MethodPasskey)
	if err != nil {
		return err
	}
	ch, err := h.Auth.Challenge(ctx, f.Token, auth.MethodPasskey)
	if err != nil {
		return err
	}
	f.Write(w)
	return reply(w, map[string]any{"options": ch.Options})
}

//h:key account.passkey_finish
//h:method POST
//h:path /account/passkey/finish
//h:auth session
//h:desc Store the new passkey
func (h *H) AccountPasskeyFinish(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	token, _, err := h.flowOf(r, auth.PurposeEnroll)
	if err != nil {
		return err
	}
	body, err := credential(r)
	if err != nil {
		return err
	}
	f, err := h.Auth.Prove(ctx, token, passkey.Response(body))
	if err != nil {
		return err
	}
	res, err := h.Auth.Finish(ctx, f.Token, auth.FactorLabel(r.URL.Query().Get("label")))
	if err != nil {
		return err
	}
	res.Write(w)
	return reply(w, map[string]any{"recovery_codes": res.RecoveryCodes, "next": adminroutes.AccountSecurity().URL()})
}

// TOTPForm is the code from the authenticator app.
type TOTPForm struct {
	*forms.Form
	Code *forms.Field[string]
}

func NewTOTPForm() *TOTPForm {
	f := &TOTPForm{Form: forms.New()}
	f.Code = f.Text("code").Label(L10nCode).Help(L10nTOTPHelp).Required().Is(rule.Matches(sixDigits))
	return f
}

//h:key account.totp_start
//h:method POST
//h:path /account/totp
//h:auth session
//h:desc Start adding an authenticator app
func (h *H) AccountTOTPStart(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	sess, _ := auth.From(ctx)
	if stale, err := h.requireFresh(w, r, adminroutes.AccountSecurity().URL()); stale || err != nil {
		return err
	}
	f, err := h.Auth.Enroll(ctx, sess, auth.MethodTOTP)
	if err != nil {
		return err
	}
	ch, err := h.Auth.Challenge(ctx, f.Token, auth.MethodTOTP)
	if err != nil {
		return err
	}
	f.Write(w)
	noStore(w) // the page holds the authenticator's secret
	return h.page(w, r, http.StatusOK, L10nAddTOTP, totpPage(ch.TOTP, NewTOTPForm()))
}

//h:key account.totp_finish
//h:method POST
//h:path /account/totp/finish
//h:auth session
//h:desc Check the first authenticator code
func (h *H) AccountTOTPFinish(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	token, _, err := h.flowOf(r, auth.PurposeEnroll)
	if err != nil {
		return err
	}
	f := NewTOTPForm()
	if !f.Submit(ctx, r) {
		return h.totpAgain(w, r, token, f, http.StatusUnprocessableEntity)
	}
	flow, err := h.Auth.Prove(ctx, token, auth.TOTP(f.Code.Value()))
	if err != nil {
		f.Code.Fail(err)
		return h.totpAgain(w, r, token, f, handlersStatus(err))
	}
	res, err := h.Auth.Finish(ctx, flow.Token, auth.FactorLabel("Authenticator app"))
	if err != nil {
		return err
	}
	res.Write(w)
	if len(res.RecoveryCodes) > 0 {
		noStore(w) // shown once
		return h.page(w, r, http.StatusOK, L10nRecovery, recoveryPage(res.RecoveryCodes))
	}
	return h.back(w, r, L10nFactorAdded)
}

// totpAgain shows the key again with the form's errors: the challenge for
// an enrollment in progress answers the same secret.
func (h *H) totpAgain(w http.ResponseWriter, r *http.Request, token string, f *TOTPForm, status int) error {
	ch, err := h.Auth.Challenge(r.Context(), token, auth.MethodTOTP)
	if err != nil {
		return err
	}
	noStore(w)
	return h.page(w, r, status, L10nAddTOTP, totpPage(ch.TOTP, f))
}

//h:key account.factor_remove
//h:method POST
//h:path /account/factors/{id}/remove
//h:auth session
//h:param id label Factor
//h:desc Remove a second factor
func (h *H) AccountFactorRemove(w http.ResponseWriter, r *http.Request, id string) error {
	ctx := r.Context()
	sess, _ := auth.From(ctx)
	if stale, err := h.requireFresh(w, r, adminroutes.AccountSecurity().URL()); stale || err != nil {
		return err
	}
	if err := h.Auth.RemoveFactor(ctx, sess, id); err != nil {
		return err
	}
	return h.back(w, r, L10nFactorGone)
}

// ---- Web Push (messages/webpush) ----

//h:key account.push_key
//h:method GET
//h:path /account/push/key
//h:perm talks.manage Manage talks
//h:desc The public key a browser subscribes with
func (h *H) AccountPushKey(w http.ResponseWriter, r *http.Request) error {
	return reply(w, map[string]string{"key": h.Settings.MessagesWebPushVAPIDPublicKey()})
}

//h:key account.push_subscribe
//h:method POST
//h:path /account/push
//h:perm talks.manage Manage talks
//h:desc Subscribe this browser to talk notifications
func (h *H) AccountPushSubscribe(w http.ResponseWriter, r *http.Request) error {
	sess, _ := auth.From(r.Context())
	raw, err := credential(r)
	if err != nil {
		return err
	}
	if err := h.Store.Subscribe(r.Context(), string(sess.User), raw); err != nil {
		return err
	}
	return reply(w, map[string]bool{"ok": true})
}

//h:key account.push_unsubscribe
//h:method POST
//h:path /account/push/unsubscribe
//h:perm talks.manage Manage talks
//h:desc Stop talk notifications in this browser
func (h *H) AccountPushUnsubscribe(w http.ResponseWriter, r *http.Request) error {
	sess, _ := auth.From(r.Context())
	raw, err := credential(r)
	if err != nil {
		return err
	}
	var body struct {
		Endpoint string `json:"endpoint"`
	}
	if err := json.Unmarshal(raw, &body); err != nil || body.Endpoint == "" {
		return confab.ErrBadSubscription
	}
	if err := h.Store.Unsubscribe(r.Context(), string(sess.User), body.Endpoint); err != nil {
		return err
	}
	return reply(w, map[string]bool{"ok": true})
}

//h:key account.device_forget
//h:method POST
//h:path /account/devices/{id}/forget
//h:auth session
//h:param id label Device
//h:desc Forget a remembered browser
func (h *H) AccountDeviceForget(w http.ResponseWriter, r *http.Request, id string) error {
	sess, _ := auth.From(r.Context())
	// ForgetDevice takes the user too, so an id from the request can't reach
	// someone else's browser.
	if err := h.Auth.ForgetDevice(r.Context(), sess.User, auth.DeviceID(id)); err != nil {
		return err
	}
	return h.back(w, r, L10nDeviceForgotten)
}

//h:key account.oidc_link
//h:method POST
//h:path /account/oidc
//h:auth session
//h:desc Link the identity provider to your account
func (h *H) AccountOIDCLink(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	sess, _ := auth.From(ctx)
	if stale, err := h.requireFresh(w, r, adminroutes.AccountSecurity().URL()); stale || err != nil {
		return err
	}
	f, err := h.Auth.Enroll(ctx, sess, h.method())
	if err != nil {
		return err
	}
	return h.toProvider(w, r, f)
}

//h:key account.oidc_unlink
//h:method POST
//h:path /account/identities/{id}/unlink
//h:auth session
//h:param id label Identity
//h:desc Unlink a sign-in
func (h *H) AccountOIDCUnlink(w http.ResponseWriter, r *http.Request, id string) error {
	ctx := r.Context()
	sess, _ := auth.From(ctx)
	if stale, err := h.requireFresh(w, r, adminroutes.AccountSecurity().URL()); stale || err != nil {
		return err
	}
	if err := h.Auth.Unlink(ctx, sess, id); err != nil {
		return err
	}
	return h.back(w, r, L10nUnlinked)
}

// back carries a toast to the security page.
func (h *H) back(w http.ResponseWriter, r *http.Request, msg i18n.Ter) error {
	h.Flash.Add(r.Context(), middleware.LevelSuccess, msg)
	return middleware.Redirect(w, r, adminroutes.AccountSecurity())
}

// ---- step-up ----

// Fresh is the window a second-factor proof counts for a dangerous action
// (the setting security.step_up_window).
func (h *H) fresh() auth.Requirement { return auth.Within(h.Settings.SecurityStepUpWindow()) }

// requireFresh answers a stale proof with a redirect through a step-up and
// back to where the person was. When stale is true the response is written
// and the handler returns nil.
func (h *H) requireFresh(w http.ResponseWriter, r *http.Request, fallback string) (stale bool, err error) {
	err = h.Auth.Check(r.Context(), h.fresh())
	if err == nil {
		return false, nil
	}
	if !errors.Is(err, auth.ErrStale) {
		return false, err
	}
	back := fallback
	if u, perr := url.Parse(r.Header.Get("HX-Current-URL")); perr == nil && localPath(u.Path) {
		back = u.RequestURI()
	}
	return true, middleware.Redirect(w, r, ui.URL(stepUpURL(back)))
}

// stepUpURL is the step-up page that returns to back.
func stepUpURL(back string) string {
	return adminroutes.StepUp().URL() + "?next=" + url.QueryEscape(back)
}

//h:key step_up
//h:method GET
//h:path /account/step-up
//h:auth session
//h:desc Confirm it's you
func (h *H) StepUp(w http.ResponseWriter, r *http.Request) error {
	next := r.URL.Query().Get("next")
	if !localPath(next) {
		next = adminroutes.Dashboard().URL()
	}
	return h.page(w, r, http.StatusOK, L10nStepUp, stepUpPage(next))
}

//h:key step_up.start
//h:method POST
//h:path /account/step-up
//h:auth session
//h:desc Start a step-up
func (h *H) StepUpStart(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	sess, _ := auth.From(ctx)
	next := r.FormValue("next")
	if !localPath(next) {
		next = adminroutes.Dashboard().URL()
	}
	f, err := h.Auth.StepUp(ctx, sess)
	if err != nil {
		return err
	}
	if !slices.Contains(f.Offers, auth.MethodPasskey) && !slices.Contains(f.Offers, auth.MethodTOTP) &&
		slices.Contains(f.Offers, auth.MethodEmailCode) {
		if _, err := h.Auth.Challenge(ctx, f.Token, auth.MethodEmailCode); err != nil {
			return err
		}
	}
	f.Write(w)
	return middleware.Redirect(w, r, ui.URL(adminroutes.StepUpProof().URL()+"?next="+url.QueryEscape(next)))
}

//h:key step_up.proof
//h:method GET
//h:path /account/step-up/proof
//h:auth session
//h:desc Prove your second factor
func (h *H) StepUpProof(w http.ResponseWriter, r *http.Request) error {
	next := r.URL.Query().Get("next")
	if !localPath(next) {
		next = adminroutes.Dashboard().URL()
	}
	_, flow, err := h.flowOf(r, auth.PurposeStepUp)
	if err != nil {
		return err
	}
	return h.page(w, r, http.StatusOK, L10nStepUp, stepUpProofPage(flow, next, NewCodeForm()))
}

//h:key step_up.verify
//h:method POST
//h:path /account/step-up/proof
//h:auth session
//h:desc Check the code
func (h *H) StepUpVerify(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	token, flow, err := h.flowOf(r, auth.PurposeStepUp)
	if err != nil {
		return err
	}
	next := r.FormValue("next")
	if !localPath(next) {
		next = adminroutes.Dashboard().URL()
	}
	f := NewCodeForm()
	if !f.Submit(ctx, r) {
		return h.page(w, r, http.StatusUnprocessableEntity, L10nStepUp, stepUpProofPage(flow, next, f))
	}
	proof := auth.EmailCode(f.Code.Value())
	if slices.Contains(flow.Offers, auth.MethodTOTP) {
		proof = auth.TOTP(f.Code.Value())
	}
	if _, err := h.Auth.Prove(ctx, token, proof); err != nil {
		f.Code.Fail(err)
		return h.page(w, r, handlersStatus(err), L10nStepUp, stepUpProofPage(flow, next, f))
	}
	res, err := h.Auth.Finish(ctx, token)
	if err != nil {
		return err
	}
	res.Write(w)
	http.Redirect(w, r, next, http.StatusSeeOther)
	return nil
}

func hasOffer(f auth.Flow, method string) bool { return slices.Contains(f.Offers, method) }
