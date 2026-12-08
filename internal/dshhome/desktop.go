package dshhome

// Session is one session as DSH Desktop's dsh plugin tells of it (desktop.sessions): the one
// schema discovery and dsh's channel (internal/harness/dsh) read it in.
type Session struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspaceId,omitempty"`
	Cwd         string `json:"cwd,omitempty"`
	Title       string `json:"title,omitempty"`
	Last        int64  `json:"last,omitempty"` // ms, its last message
	UpdatedAt   int64  `json:"updatedAt,omitempty"`
	Sub         bool   `json:"sub,omitempty"`
	Parent      string `json:"parent,omitempty"`
	Ended       bool   `json:"ended,omitempty"` // its last turn ended
	// Open: loaded in DSH Desktop; Running: its agent at work.
	Open     bool `json:"open,omitempty"`
	Running  bool `json:"running,omitempty"`
	Archived bool `json:"archived,omitempty"`
}
