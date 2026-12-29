package api

// UpdateState is the carried state "update" and GET /v1/internal/update: whether a newer Iridium is out.
// The page puts a dot on the settings gear while Available.
type UpdateState struct {
	Current   string `json:"current"`
	Latest    string `json:"latest,omitempty"`
	Notes     string `json:"notes,omitempty"`
	Available bool   `json:"available"`
	Source    bool   `json:"source"` // an update source is configured
	// Size is Latest's download in bytes (0 unknown); Got how much of it came, while downloading.
	Size      int64            `json:"size,omitempty"`
	Got       int64            `json:"got,omitempty"`
	CheckedAt int64            `json:"checkedAt,omitempty"` // ms
	// AppSizes holds the byte sizes of desktop app installers from the latest release, by asset name.
	AppSizes map[string]int64 `json:"appSizes,omitempty"`
	// Phase: idle, checking, downloading, restarting or failed (Error says why).
	Phase string `json:"phase"`
	Error string `json:"error,omitempty"`
	// PID and Managed are populated only on bare local-socket requests so a runtime can adopt an
	// orphaned managed daemon without touching a user's foreground `ir serve`.
	PID     int  `json:"pid,omitempty"`
	Managed bool `json:"managed,omitempty"`
}

// ApplyUpdate is POST /v1/internal/update. Force installs the latest even when it is not newer (a dev
// build is never older than anything).
type ApplyUpdate struct {
	Force bool `json:"force,omitempty"`
}
