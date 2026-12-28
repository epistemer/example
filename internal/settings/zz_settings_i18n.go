// Code generated from labels by github.com/epistemer/i18n. DO NOT EDIT.

package settings

import "github.com/epistemer/i18n"

var (
	L10nLog                            = i18n.Key("settings.log", "Logging")
	L10nLogLevel                       = i18n.Key("settings.log.level", "Minimum log level")
	L10nLogFormat                      = i18n.Key("settings.log.format", "Output format")
	L10nServer                         = i18n.Key("settings.server", "HTTP server")
	L10nServerAddr                     = i18n.Key("settings.server.addr", "Address to listen on")
	L10nServerPublicURL                = i18n.Key("settings.server.public_url", "Address people reach the app at")
	L10nServerShutdownTimeout          = i18n.Key("settings.server.shutdown_timeout", "How long to wait for requests to finish when stopping")
	L10nStorage                        = i18n.Key("settings.storage", "Storage")
	L10nStorageBolt                    = i18n.Key("settings.storage.bolt", "Store file: settings, translations and sign-ins")
	L10nStorageFiles                   = i18n.Key("settings.storage.files", "Directory of uploaded files")
	L10nStorageMaxSlideSize            = i18n.Key("settings.storage.max_slide_size", "Largest slide file a speaker may attach")
	L10nPhotos                         = i18n.Key("settings.photos", "Speaker photo store")
	L10nPhotosEndpoint                 = i18n.Key("settings.photos.endpoint", "S3-compatible endpoint, such as https://s3.example.org; empty keeps photos on disk")
	L10nPhotosBucket                   = i18n.Key("settings.photos.bucket", "Bucket name")
	L10nPhotosRegion                   = i18n.Key("settings.photos.region", "Region the requests are signed for")
	L10nPhotosAccessKey                = i18n.Key("settings.photos.access_key", "Access key id")
	L10nPhotosSecretKey                = i18n.Key("settings.photos.secret_key", "Secret access key")
	L10nDB                             = i18n.Key("settings.db", "Database")
	L10nDBURL                          = i18n.Key("settings.db.url", "PostgreSQL connection URL")
	L10nAuth                           = i18n.Key("settings.auth", "Sign-in and sessions")
	L10nAuthIssuer                     = i18n.Key("settings.auth.issuer", "Issuer: the name in tokens and authenticator apps")
	L10nAuthSecret                     = i18n.Key("settings.auth.secret", "Master secret, at least 32 bytes; every key is derived from it")
	L10nAuthSecretPrevious             = i18n.Key("settings.auth.secret_previous", "Previous master secret, while rotating")
	L10nAuthTrustedOrigins             = i18n.Key("settings.auth.trusted_origins", "Origins whose cross-origin requests are trusted")
	L10nAuthSession                    = i18n.Key("settings.auth.session", "Sessions")
	L10nAuthSessionIdle                = i18n.Key("settings.auth.session.idle", "Idle lifetime of a session")
	L10nAuthSessionRememberedIdle      = i18n.Key("settings.auth.session.remembered_idle", "Idle lifetime of a remembered session")
	L10nAuthSessionLifetime            = i18n.Key("settings.auth.session.lifetime", "Longest lifetime of a session, whatever its use")
	L10nAuthSessionMax                 = i18n.Key("settings.auth.session.max", "Most live sessions a user may hold; 0 for no cap")
	L10nAuthConfirm                    = i18n.Key("settings.auth.confirm", "Confirmations of one action")
	L10nAuthConfirmLifetime            = i18n.Key("settings.auth.confirm.lifetime", "How long a confirmation may wait to be spent")
	L10nAuthPIN                        = i18n.Key("settings.auth.pin", "PINs")
	L10nAuthPINLength                  = i18n.Key("settings.auth.pin.length", "Digits in a PIN")
	L10nAuthPINTries                   = i18n.Key("settings.auth.pin.tries", "Wrong PINs in a row that lock it")
	L10nAuthAccess                     = i18n.Key("settings.auth.access", "Access tokens")
	L10nAuthAccessLifetime             = i18n.Key("settings.auth.access.lifetime", "Lifetime of an access token")
	L10nAuthRefresh                    = i18n.Key("settings.auth.refresh", "Refresh tokens")
	L10nAuthRefreshGrace               = i18n.Key("settings.auth.refresh.grace", "How long a replaced refresh token still returns its successor")
	L10nAuthFlow                       = i18n.Key("settings.auth.flow", "Sign-in flows")
	L10nAuthFlowLifetime               = i18n.Key("settings.auth.flow.lifetime", "Lifetime of a sign-in flow")
	L10nAuthFresh                      = i18n.Key("settings.auth.fresh", "Fresh proofs")
	L10nAuthFreshWindow                = i18n.Key("settings.auth.fresh.window", "How recent a proof must be to change a factor")
	L10nAuthCode                       = i18n.Key("settings.auth.code", "Codes sent by email or SMS")
	L10nAuthCodeLength                 = i18n.Key("settings.auth.code.length", "Digits in a code")
	L10nAuthCodeLifetime               = i18n.Key("settings.auth.code.lifetime", "Lifetime of a code")
	L10nAuthCodeTries                  = i18n.Key("settings.auth.code.tries", "Wrong tries a code allows")
	L10nAuthCodeResend                 = i18n.Key("settings.auth.code.resend", "Wait before another code may be sent")
	L10nAuthCodeHourly                 = i18n.Key("settings.auth.code.hourly", "Codes a user may be sent in an hour")
	L10nAuthLink                       = i18n.Key("settings.auth.link", "Links sent by email")
	L10nAuthLinkLifetime               = i18n.Key("settings.auth.link.lifetime", "Lifetime of a recovery link")
	L10nAuthInvitation                 = i18n.Key("settings.auth.invitation", "Invitations")
	L10nAuthInvitationLifetime         = i18n.Key("settings.auth.invitation.lifetime", "Lifetime of an invitation")
	L10nAuthDevice                     = i18n.Key("settings.auth.device", "Registered devices")
	L10nAuthDeviceLifetime             = i18n.Key("settings.auth.device.lifetime", "Lifetime of a registered device")
	L10nAuthPassword                   = i18n.Key("settings.auth.password", "Passwords")
	L10nAuthPasswordMinLength          = i18n.Key("settings.auth.password.min_length", "Fewest characters in a password")
	L10nAuthPasswordMinScore           = i18n.Key("settings.auth.password.min_score", "Least strength a new password needs, 3 or 4")
	L10nAuthPasswordMemory             = i18n.Key("settings.auth.password.memory", "Memory for each password hash, in MiB")
	L10nAuthPasswordTime               = i18n.Key("settings.auth.password.time", "Passes of each password hash")
	L10nAuthPasswordConcurrency        = i18n.Key("settings.auth.password.concurrency", "Password hashes at once")
	L10nAuthThrottle                   = i18n.Key("settings.auth.throttle", "Throttling of wrong proofs")
	L10nAuthThrottleFree               = i18n.Key("settings.auth.throttle.free", "Failures before waits start")
	L10nAuthThrottleCeiling            = i18n.Key("settings.auth.throttle.ceiling", "Longest wait")
	L10nAuthThrottleWindow             = i18n.Key("settings.auth.throttle.window", "Time without a failure after which a counter starts again")
	L10nAuthCookie                     = i18n.Key("settings.auth.cookie", "Cookies")
	L10nAuthCookieInsecure             = i18n.Key("settings.auth.cookie.insecure", "Drop Secure and the __Host- prefix, for development over plain HTTP")
	L10nAuthPasskey                    = i18n.Key("settings.auth.passkey", "Passkeys")
	L10nAuthPasskeyDomain              = i18n.Key("settings.auth.passkey.domain", "Domain passkeys are bound to: the site's, without scheme or port")
	L10nAuthPasskeyOrigins             = i18n.Key("settings.auth.passkey.origins", "Origins passkeys may be used from; https://<domain> when empty")
	L10nAuthOIDC                       = i18n.Key("settings.auth.oidc", "Sign-in with an OpenID Connect provider")
	L10nAuthOIDCProvider               = i18n.Key("settings.auth.oidc.provider", "Provider's name, as in its sign-in method oidc_<provider>")
	L10nAuthOIDCIssuer                 = i18n.Key("settings.auth.oidc.issuer", "Provider's issuer URL")
	L10nAuthOIDCClientID               = i18n.Key("settings.auth.oidc.client_id", "Client ID the provider gave the app")
	L10nAuthOIDCClientSecret           = i18n.Key("settings.auth.oidc.client_secret", "Client secret; empty for a public client")
	L10nAuthOIDCRedirectURL            = i18n.Key("settings.auth.oidc.redirect_url", "Callback URL the provider redirects to")
	L10nAuthOIDCScopes                 = i18n.Key("settings.auth.oidc.scopes", "Scopes beyond openid; email and profile when empty")
	L10nAuthOIDCTwoFactors             = i18n.Key("settings.auth.oidc.two_factors", "The provider's sign-in counts as two factors")
	L10nSecurity                       = i18n.Key("settings.security", "Security")
	L10nSecurityStepUpWindow           = i18n.Key("settings.security.step_up_window", "How long a proof of the second factor stays fresh for dangerous actions")
	L10nTheme                          = i18n.Key("settings.theme", "Theme")
	L10nThemeBrandColor                = i18n.Key("settings.theme.brand_color", "Brand colour")
	L10nThemeDangerColor               = i18n.Key("settings.theme.danger_color", "Danger colour")
	L10nThemeWarningColor              = i18n.Key("settings.theme.warning_color", "Warning colour")
	L10nThemeSuccessColor              = i18n.Key("settings.theme.success_color", "Success colour")
	L10nThemeInfoColor                 = i18n.Key("settings.theme.info_color", "Information colour")
	L10nThemeFontSans                  = i18n.Key("settings.theme.font_sans", "Text font")
	L10nThemeFontMono                  = i18n.Key("settings.theme.font_mono", "Code font")
	L10nThemeRadius                    = i18n.Key("settings.theme.radius", "Corner radius")
	L10nI18n                           = i18n.Key("settings.i18n", "Translations")
	L10nI18nDefaultLocale              = i18n.Key("settings.i18n.default_locale", "Locale for visitors without a chosen locale; empty means the source locale")
	L10nMessages                       = i18n.Key("settings.messages", "Message delivery and outbox")
	L10nMessagesOutbox                 = i18n.Key("settings.messages.outbox", "The outbox's own bbolt file")
	L10nMessagesRetryAttempts          = i18n.Key("settings.messages.retry.attempts", "Maximum delivery attempts per message")
	L10nMessagesRetryMaxAge            = i18n.Key("settings.messages.retry.max_age", "Maximum age for retrying a queued message")
	L10nMessagesAttemptTimeout         = i18n.Key("settings.messages.attempt_timeout", "Per-attempt delivery timeout and claim lease duration")
	L10nMessagesRetention              = i18n.Key("settings.messages.retention", "How long terminal delivery records are kept before pruning")
	L10nMessagesMaxSize                = i18n.Key("settings.messages.max_size", "Maximum rendered message envelope size in bytes")
	L10nMessagesEmail                  = i18n.Key("settings.messages.email", "Outgoing email")
	L10nMessagesEmailTransport         = i18n.Key("settings.messages.email.transport", "Email delivery transport")
	L10nMessagesEmailFromAddress       = i18n.Key("settings.messages.email.from.address", "Sender From email address")
	L10nMessagesEmailFromName          = i18n.Key("settings.messages.email.from.name", "Sender From display name")
	L10nMessagesEmailDomain            = i18n.Key("settings.messages.email.domain", "Domain for Message-ID headers; uses from.address domain when empty")
	L10nMessagesDir                    = i18n.Key("settings.messages.dir", "Development file transport directory")
	L10nMessagesDirPath                = i18n.Key("settings.messages.dir.path", "Directory where delivered messages are written")
	L10nMessagesSMTP                   = i18n.Key("settings.messages.smtp", "SMTP email transport")
	L10nMessagesSMTPHost               = i18n.Key("settings.messages.smtp.host", "SMTP server host")
	L10nMessagesSMTPPort               = i18n.Key("settings.messages.smtp.port", "SMTP server port")
	L10nMessagesSMTPUsername           = i18n.Key("settings.messages.smtp.username", "SMTP authentication username")
	L10nMessagesSMTPPassword           = i18n.Key("settings.messages.smtp.password", "SMTP authentication password")
	L10nMessagesSMTPTLS                = i18n.Key("settings.messages.smtp.tls", "SMTP transport encryption mode")
	L10nMessagesSMTPTimeout            = i18n.Key("settings.messages.smtp.timeout", "Per-connection SMTP timeout")
	L10nMessagesWebPush                = i18n.Key("settings.messages.webpush", "Web Push VAPID delivery")
	L10nMessagesWebPushVAPIDPublicKey  = i18n.Key("settings.messages.webpush.vapid_public_key", "VAPID P-256 public key, base64url-encoded; required by the command that sends push")
	L10nMessagesWebPushVAPIDPrivateKey = i18n.Key("settings.messages.webpush.vapid_private_key", "VAPID P-256 private key, base64url-encoded; required by the command that sends push")
	L10nMessagesWebPushSubscriber      = i18n.Key("settings.messages.webpush.subscriber", "VAPID contact URI (mailto: or https:); required by the command that sends push")
	L10nCFP                            = i18n.Key("settings.cfp", "Call for papers")
	L10nCFPClosed                      = i18n.Key("settings.cfp.closed", "Refuse new talks")
	L10nCFPClosesAt                    = i18n.Key("settings.cfp.closes_at", "When the call for papers closes by itself (empty: never)")
	L10nCFPMaxTalks                    = i18n.Key("settings.cfp.max_talks", "Talks a speaker may give at one event")
	L10nCFPDefaultLevel                = i18n.Key("settings.cfp.default_level", "Level a new talk starts at")
	L10nCFPDefaultDuration             = i18n.Key("settings.cfp.default_duration", "Length a new talk starts at")
	L10nDemo                           = i18n.Key("settings.demo", "Demo data")
	L10nDemoEmail                      = i18n.Key("settings.demo.email", "Organiser's email address")
	L10nDemoName                       = i18n.Key("settings.demo.name", "Organiser's name")
	L10nDemoPassword                   = i18n.Key("settings.demo.password", "Organiser's password")
)

// l10n holds every label that has a path.
var l10n = map[string]i18n.TKer{
	"log":                                L10nLog,
	"log.level":                          L10nLogLevel,
	"log.level.debug":                    i18n.Key("settings.log.level.debug", "debug"),
	"log.level.info":                     i18n.Key("settings.log.level.info", "info"),
	"log.level.warn":                     i18n.Key("settings.log.level.warn", "warn"),
	"log.level.error":                    i18n.Key("settings.log.level.error", "error"),
	"log.format":                         L10nLogFormat,
	"log.format.text":                    i18n.Key("settings.log.format.text", "text"),
	"log.format.json":                    i18n.Key("settings.log.format.json", "json"),
	"server":                             L10nServer,
	"server.addr":                        L10nServerAddr,
	"server.public_url":                  L10nServerPublicURL,
	"server.shutdown_timeout":            L10nServerShutdownTimeout,
	"storage":                            L10nStorage,
	"storage.bolt":                       L10nStorageBolt,
	"storage.files":                      L10nStorageFiles,
	"storage.max_slide_size":             L10nStorageMaxSlideSize,
	"photos":                             L10nPhotos,
	"photos.endpoint":                    L10nPhotosEndpoint,
	"photos.bucket":                      L10nPhotosBucket,
	"photos.region":                      L10nPhotosRegion,
	"photos.access_key":                  L10nPhotosAccessKey,
	"photos.secret_key":                  L10nPhotosSecretKey,
	"db":                                 L10nDB,
	"db.url":                             L10nDBURL,
	"auth":                               L10nAuth,
	"auth.issuer":                        L10nAuthIssuer,
	"auth.secret":                        L10nAuthSecret,
	"auth.secret_previous":               L10nAuthSecretPrevious,
	"auth.trusted_origins":               L10nAuthTrustedOrigins,
	"auth.session":                       L10nAuthSession,
	"auth.session.idle":                  L10nAuthSessionIdle,
	"auth.session.remembered_idle":       L10nAuthSessionRememberedIdle,
	"auth.session.lifetime":              L10nAuthSessionLifetime,
	"auth.session.max":                   L10nAuthSessionMax,
	"auth.confirm":                       L10nAuthConfirm,
	"auth.confirm.lifetime":              L10nAuthConfirmLifetime,
	"auth.pin":                           L10nAuthPIN,
	"auth.pin.length":                    L10nAuthPINLength,
	"auth.pin.tries":                     L10nAuthPINTries,
	"auth.access":                        L10nAuthAccess,
	"auth.access.lifetime":               L10nAuthAccessLifetime,
	"auth.refresh":                       L10nAuthRefresh,
	"auth.refresh.grace":                 L10nAuthRefreshGrace,
	"auth.flow":                          L10nAuthFlow,
	"auth.flow.lifetime":                 L10nAuthFlowLifetime,
	"auth.fresh":                         L10nAuthFresh,
	"auth.fresh.window":                  L10nAuthFreshWindow,
	"auth.code":                          L10nAuthCode,
	"auth.code.length":                   L10nAuthCodeLength,
	"auth.code.lifetime":                 L10nAuthCodeLifetime,
	"auth.code.tries":                    L10nAuthCodeTries,
	"auth.code.resend":                   L10nAuthCodeResend,
	"auth.code.hourly":                   L10nAuthCodeHourly,
	"auth.link":                          L10nAuthLink,
	"auth.link.lifetime":                 L10nAuthLinkLifetime,
	"auth.invitation":                    L10nAuthInvitation,
	"auth.invitation.lifetime":           L10nAuthInvitationLifetime,
	"auth.device":                        L10nAuthDevice,
	"auth.device.lifetime":               L10nAuthDeviceLifetime,
	"auth.password":                      L10nAuthPassword,
	"auth.password.min_length":           L10nAuthPasswordMinLength,
	"auth.password.min_score":            L10nAuthPasswordMinScore,
	"auth.password.memory":               L10nAuthPasswordMemory,
	"auth.password.time":                 L10nAuthPasswordTime,
	"auth.password.concurrency":          L10nAuthPasswordConcurrency,
	"auth.throttle":                      L10nAuthThrottle,
	"auth.throttle.free":                 L10nAuthThrottleFree,
	"auth.throttle.ceiling":              L10nAuthThrottleCeiling,
	"auth.throttle.window":               L10nAuthThrottleWindow,
	"auth.cookie":                        L10nAuthCookie,
	"auth.cookie.insecure":               L10nAuthCookieInsecure,
	"auth.passkey":                       L10nAuthPasskey,
	"auth.passkey.domain":                L10nAuthPasskeyDomain,
	"auth.passkey.origins":               L10nAuthPasskeyOrigins,
	"auth.oidc":                          L10nAuthOIDC,
	"auth.oidc.provider":                 L10nAuthOIDCProvider,
	"auth.oidc.issuer":                   L10nAuthOIDCIssuer,
	"auth.oidc.client_id":                L10nAuthOIDCClientID,
	"auth.oidc.client_secret":            L10nAuthOIDCClientSecret,
	"auth.oidc.redirect_url":             L10nAuthOIDCRedirectURL,
	"auth.oidc.scopes":                   L10nAuthOIDCScopes,
	"auth.oidc.two_factors":              L10nAuthOIDCTwoFactors,
	"security":                           L10nSecurity,
	"security.step_up_window":            L10nSecurityStepUpWindow,
	"theme":                              L10nTheme,
	"theme.brand_color":                  L10nThemeBrandColor,
	"theme.danger_color":                 L10nThemeDangerColor,
	"theme.warning_color":                L10nThemeWarningColor,
	"theme.success_color":                L10nThemeSuccessColor,
	"theme.info_color":                   L10nThemeInfoColor,
	"theme.font_sans":                    L10nThemeFontSans,
	"theme.font_mono":                    L10nThemeFontMono,
	"theme.radius":                       L10nThemeRadius,
	"i18n":                               L10nI18n,
	"i18n.default_locale":                L10nI18nDefaultLocale,
	"messages":                           L10nMessages,
	"messages.outbox":                    L10nMessagesOutbox,
	"messages.retry.attempts":            L10nMessagesRetryAttempts,
	"messages.retry.max_age":             L10nMessagesRetryMaxAge,
	"messages.attempt_timeout":           L10nMessagesAttemptTimeout,
	"messages.retention":                 L10nMessagesRetention,
	"messages.max_size":                  L10nMessagesMaxSize,
	"messages.email":                     L10nMessagesEmail,
	"messages.email.transport":           L10nMessagesEmailTransport,
	"messages.email.transport.smtp":      i18n.Key("settings.messages.email.transport.smtp", "smtp"),
	"messages.email.transport.dir":       i18n.Key("settings.messages.email.transport.dir", "dir"),
	"messages.email.from.address":        L10nMessagesEmailFromAddress,
	"messages.email.from.name":           L10nMessagesEmailFromName,
	"messages.email.domain":              L10nMessagesEmailDomain,
	"messages.dir":                       L10nMessagesDir,
	"messages.dir.path":                  L10nMessagesDirPath,
	"messages.smtp":                      L10nMessagesSMTP,
	"messages.smtp.host":                 L10nMessagesSMTPHost,
	"messages.smtp.port":                 L10nMessagesSMTPPort,
	"messages.smtp.username":             L10nMessagesSMTPUsername,
	"messages.smtp.password":             L10nMessagesSMTPPassword,
	"messages.smtp.tls":                  L10nMessagesSMTPTLS,
	"messages.smtp.tls.starttls":         i18n.Key("settings.messages.smtp.tls.starttls", "starttls"),
	"messages.smtp.tls.implicit":         i18n.Key("settings.messages.smtp.tls.implicit", "implicit"),
	"messages.smtp.tls.none":             i18n.Key("settings.messages.smtp.tls.none", "none"),
	"messages.smtp.timeout":              L10nMessagesSMTPTimeout,
	"messages.webpush":                   L10nMessagesWebPush,
	"messages.webpush.vapid_public_key":  L10nMessagesWebPushVAPIDPublicKey,
	"messages.webpush.vapid_private_key": L10nMessagesWebPushVAPIDPrivateKey,
	"messages.webpush.subscriber":        L10nMessagesWebPushSubscriber,
	"cfp":                                L10nCFP,
	"cfp.closed":                         L10nCFPClosed,
	"cfp.closes_at":                      L10nCFPClosesAt,
	"cfp.max_talks":                      L10nCFPMaxTalks,
	"cfp.default_level":                  L10nCFPDefaultLevel,
	"cfp.default_duration":               L10nCFPDefaultDuration,
	"demo":                               L10nDemo,
	"demo.email":                         L10nDemoEmail,
	"demo.name":                          L10nDemoName,
	"demo.password":                      L10nDemoPassword,
}

// L10n returns the label at path, or nil when there is none.
func L10n(path string) i18n.TKer { return l10n[path] }
