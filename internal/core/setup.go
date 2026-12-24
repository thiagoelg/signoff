package core

// Setup is how far the user is with everything that Signoff needs.
type Setup struct {
	GH  Tool `json:"gh"`
	Git Tool `json:"git"`
	// Download is the last attempt to download the GitHub CLI.
	Download *Download `json:"download,omitempty"`
	// Accounts are the logins of the GitHub CLI.
	Accounts []HostInfo `json:"accounts"`
	// Login is the last attempt to log in, until it succeeds.
	Login *Login `json:"login,omitempty"`
}

// Tool is a program that has to be on this computer.
type Tool struct {
	Found bool `json:"found"`
	// Command installs the tool. It is empty when no package manager is known.
	Command string `json:"command,omitempty"`
	Page    string `json:"page"`
	// CanDownload tells whether Signoff can get the tool by itself.
	CanDownload bool `json:"canDownload"`
}

type Download struct {
	Done    int64  `json:"done"`
	Total   int64  `json:"total"`
	Problem string `json:"problem,omitempty"`
}

type Login struct {
	Host string `json:"host"`
	// Code is what the user has to enter at Page. It is empty until GitHub has answered.
	Code    string `json:"code,omitempty"`
	Page    string `json:"page,omitempty"`
	Problem string `json:"problem,omitempty"`
}

type LoginRequest struct {
	Host string `json:"host"`
}

func (s Setup) Complete() bool { return s.GH.Found && s.Git.Found && len(s.Accounts) > 0 }
