package api

// NamePreview is a free name at draw time, empty if none are available.
type NamePreview struct {
	Name string `json:"name,omitempty"`
}

// NamePoolEntry is one name of the pool: built in (Builtin) or added. UsedEver: an agent has used it.
// Active means the name is reserved by a login or an agent, including archived agents.
type NamePoolEntry struct {
	Name     string `json:"name"`
	Builtin  bool   `json:"builtin,omitempty"`
	UsedEver bool   `json:"usedEver,omitempty"`
	Active   bool   `json:"active,omitempty"`
	// Only a full list identifies the agent holding an active name.
	Agent Agent  `json:"agent,omitempty"`
	Model string `json:"model,omitempty"`
	Role  string `json:"role,omitempty"`
}

// NamePool is GET /v1/internal/utils/names. Free counts names available for assignment.
type NamePool struct {
	Node    string          `json:"node,omitempty"`
	Entries []NamePoolEntry `json:"entries"`
	Total   int             `json:"total"`
	Active  int             `json:"active"`
	Free    int             `json:"free"`
}

// NamePoolAdd is POST /v1/internal/utils/names: names to add.
type NamePoolAdd struct {
	Names []string `json:"names"`
}

// NamePoolAddResult is the response of POST /v1/internal/utils/names. Invalid: names no agent may
// go by, not added.
type NamePoolAddResult struct {
	Node    string   `json:"node,omitempty"`
	Added   int      `json:"added"`
	Invalid []string `json:"invalid,omitempty"`
	Total   int      `json:"total"`
	Free    int      `json:"free"`
}

// NamePoolRemove is DELETE /v1/internal/utils/names: added names to take away (the built-in ones stay).
type NamePoolRemove struct {
	Names []string `json:"names"`
}

// NamePoolRemoveResult is the response of DELETE /v1/internal/utils/names. Builtin: the built-in
// names asked for, not removed.
type NamePoolRemoveResult struct {
	Node    string   `json:"node,omitempty"`
	Removed int      `json:"removed"`
	Builtin []string `json:"builtin,omitempty"`
	Total   int      `json:"total"`
	Free    int      `json:"free"`
}
