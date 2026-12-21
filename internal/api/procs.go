package api

// ProcSample is one process-tree telemetry point (procmon.Sample).
type ProcSample struct {
	At           int64   `json:"at"`
	CPUPercent   float64 `json:"cpuPercent"`
	MemBytes     uint64  `json:"memBytes"`
	ReadBPS      uint64  `json:"readBps"`
	WriteBPS     uint64  `json:"writeBps"`
	PhysReadBPS  uint64  `json:"physReadBps,omitempty"`
	PhysWriteBPS uint64  `json:"physWriteBps,omitempty"`
	Procs        int     `json:"procs"`
}

// ProcChannel links a running agent process to one of its channels by reverse lookup.
type ProcChannel struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Archived bool   `json:"archived,omitempty"`
}

// ManagedProc is one entry in GET /v1/internal/procs (a managed service, hosted agent, or tunnel).
type ManagedProc struct {
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	Kind      string        `json:"kind"`  // "self" | "service" | "agent" | "tunnel"
	State     string        `json:"state"` // "running" | "starting" | "stopped" | "failed"
	Unit      string        `json:"unit,omitempty"`
	Dir       string        `json:"dir,omitempty"`
	Version   string        `json:"version,omitempty"`
	Argv      []string      `json:"argv,omitempty"`
	Cwd       string        `json:"cwd,omitempty"`
	Restart         string        `json:"restart,omitempty"` // "no" | "on-failure" | "always"
	Port            int           `json:"port,omitempty"`
	RestartRequired bool          `json:"restartRequired,omitempty"`
	PID             int           `json:"pid,omitempty"`
	ExitCode  *int          `json:"exitCode,omitempty"`
	Signal    string        `json:"signal,omitempty"`
	StartedAt int64         `json:"startedAt,omitempty"`
	UpdatedAt int64         `json:"updatedAt,omitempty"`
	Session   string        `json:"session,omitempty"`
	Agent     string        `json:"agent,omitempty"`
	Busy      bool          `json:"busy,omitempty"`
	Channels  []ProcChannel `json:"channels,omitempty"`
	Latest    ProcSample    `json:"latest"`
	History   []ProcSample  `json:"history,omitempty"`
}

// ProcsSnapshot is the reply of GET /v1/internal/procs.
type ProcsSnapshot struct {
	At      int64         `json:"at"`
	Total   ProcSample    `json:"total"`
	History []ProcSample  `json:"history,omitempty"`
	Procs   []ManagedProc `json:"procs"`
}

// ProcSpec is the body of POST /v1/internal/procs.
type ProcSpec struct {
	ID      string            `json:"id,omitempty"`
	Name    string            `json:"name"`
	Argv    []string          `json:"argv"`
	Cwd     string            `json:"cwd,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	Restart string            `json:"restart,omitempty"` // "no" | "on-failure" | "always"
	Port    int               `json:"port,omitempty"`
	Start   *bool             `json:"start,omitempty"`
}

// ProcPatch is the body of PATCH /v1/internal/procs/{id}.
type ProcPatch struct {
	Name    *string           `json:"name,omitempty"`
	Argv    *[]string         `json:"argv,omitempty"`
	Cwd     *string           `json:"cwd,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	Restart *string           `json:"restart,omitempty"`
	Port    *int              `json:"port,omitempty"`
}

// ProcLogs is the reply of GET /v1/internal/procs/{id}/logs.
type ProcLogs struct {
	Out string `json:"out"`
	Err string `json:"err"`
	Dir string `json:"dir,omitempty"`
}

// ClearAgentsRequest is the body of POST /v1/internal/procs/clear-agents.
type ClearAgentsRequest struct {
	All bool `json:"all,omitempty"` // false: idle running agents only; true: all running agents
}

// ClearAgentsReply is the reply of POST /v1/internal/procs/clear-agents.
type ClearAgentsReply struct {
	OK      bool `json:"ok"`
	Stopped int  `json:"stopped"`
}
