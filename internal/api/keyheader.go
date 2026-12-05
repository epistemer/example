package api

// KeyHeader carries a partner API key. It is not Authorization: that header
// is the bearer carrier's, and a key is not a session.
const KeyHeader = "X-API-Key"
