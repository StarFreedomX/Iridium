package api

// WebPage is an interactive web page mounted to a channel or guild, served inside an isolated
// sandboxed iframe (static file/directory or reverse-proxied local service).
type WebPage struct {
	ID         string   `json:"id"`
	Scope      string   `json:"scope"` // "channel" | "guild"
	Target     string   `json:"target"`
	Title      string   `json:"title"`
	Kind       string   `json:"kind"` // "static" | "service"
	Path       string   `json:"path,omitempty"`
	Entry      string   `json:"entry,omitempty"`
	ProcID     string   `json:"proc_id,omitempty"`
	Port       int      `json:"port,omitempty"`
	ProcState  string   `json:"proc_state,omitempty"`
	Access     string   `json:"access"` // "all" | "members" | "selected"
	AllowUsers []string `json:"allow_users,omitempty"`
	Allowed    bool     `json:"allowed"`
	CanManage  bool     `json:"can_manage,omitempty"`
	ServeURL   string   `json:"serve_url,omitempty"`
	CreatedBy  string   `json:"created_by,omitempty"`
	CreatedAt  int64    `json:"created_at"`
	UpdatedAt  int64    `json:"updated_at"`
}

// WebPageList is GET /v1/internal/webpages' response.
type WebPageList struct {
	Pages []WebPage `json:"pages"`
}

// WebPageUpsert is POST /v1/internal/webpages' request body.
type WebPageUpsert struct {
	ID         string   `json:"id,omitempty"`
	Channel    string   `json:"channel,omitempty"`
	Guild      string   `json:"guild,omitempty"`
	Title      string   `json:"title"`
	Kind       string   `json:"kind,omitempty"` // "static" | "service"
	Path       string   `json:"path,omitempty"`
	Entry      string   `json:"entry,omitempty"`
	ProcID     string   `json:"proc_id,omitempty"`
	Port       int      `json:"port,omitempty"`
	Access     string   `json:"access,omitempty"` // "all" | "members" | "selected"
	AllowUsers []string `json:"allow_users,omitempty"`
}

// WebPagePatch is PATCH /v1/internal/webpages/{id}'s request body.
type WebPagePatch struct {
	Title      *string   `json:"title,omitempty"`
	Path       *string   `json:"path,omitempty"`
	Entry      *string   `json:"entry,omitempty"`
	ProcID     *string   `json:"proc_id,omitempty"`
	Port       *int      `json:"port,omitempty"`
	Access     *string   `json:"access,omitempty"`
	AllowUsers *[]string `json:"allow_users,omitempty"`
}

// WebPageSignal is carried on SSE key "webpages:<channel>" so clients know immediately when
// interactive web pages are mounted or updated without leaking per-caller serve tokens.
type WebPageSignal struct {
	Rev      int64  `json:"rev"`
	Count    int    `json:"count"`
	LatestID string `json:"latest_id,omitempty"`
	LatestAt int64  `json:"latest_at,omitempty"`
}
