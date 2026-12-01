package admin

// What the portal (another routes package of the same app) shares with the
// admin: the theme's context value and the stylesheet, and the form
// conversions of a talk. Findings F49 says why they are here.

// Minutes and Topics read a talk form's duration and topics.
var (
	Minutes = minutes
	Topics  = topics
)

// CSSHref is where Confab's own stylesheet is served.
const CSSHref = "/admin/assets/confab.css"
