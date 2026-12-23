package core

const (
	// ClientHeader has to be on every request that changes something. Other web
	// sites cannot send it.
	ClientHeader = "X-Signoff"
	// AgentHeader names the agent that sends a request. Such requests can write
	// drafts but publish nothing.
	AgentHeader = "X-Signoff-Agent"
)
