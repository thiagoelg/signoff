package core

const (
	// ClientHeader has to be on every request that changes something. Other web
	// sites cannot send it.
	ClientHeader = "X-Signoff"
	// AgentHeader names the agent that sends a request. Such requests can write
	// drafts but publish nothing.
	AgentHeader = "X-Signoff-Agent"
)

// WindowRequest asks the running server to open a window, or a tab of the default browser.
type WindowRequest struct {
	Route string `json:"route"`
	Tab   bool   `json:"tab"`
}

// SignIn holds a code that lets one browser use the server.
type SignIn struct {
	Code string `json:"code"`
}
