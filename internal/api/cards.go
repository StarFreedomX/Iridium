package api

type Template struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Persona string  `json:"persona"`
	Avatar  string  `json:"avatar,omitempty"`
	Folder  string  `json:"folder,omitempty"`
	Sort    float64 `json:"sort,omitempty"`
	Used    int64   `json:"used,omitempty"`
}

type NewTemplate struct {
	Name    string  `json:"name,omitempty"`
	Persona string  `json:"persona,omitempty"`
	Avatar  string  `json:"avatar,omitempty"`
	Folder  string  `json:"folder,omitempty"`
	Sort    float64 `json:"sort,omitempty"`
	Session string  `json:"session,omitempty"`
	Over    string  `json:"over,omitempty"`
}

type TemplatePatch struct {
	Name    *string  `json:"name,omitempty"`
	Persona *string  `json:"persona,omitempty"`
	Avatar  *string  `json:"avatar,omitempty"`
	Folder  *string  `json:"folder,omitempty"`
	Sort    *float64 `json:"sort,omitempty"`
}

type Appearance struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Avatar string  `json:"avatar,omitempty"`
	Folder string  `json:"folder,omitempty"`
	Sort   float64 `json:"sort,omitempty"`
	Used   int64   `json:"used,omitempty"`
}

type NewAppearance struct {
	Name    string  `json:"name,omitempty"`
	Avatar  string  `json:"avatar,omitempty"`
	Folder  string  `json:"folder,omitempty"`
	Sort    float64 `json:"sort,omitempty"`
	Session string  `json:"session,omitempty"`
	Over    string  `json:"over,omitempty"`
}

type AppearancePatch struct {
	Name   *string  `json:"name,omitempty"`
	Avatar *string  `json:"avatar,omitempty"`
	Folder *string  `json:"folder,omitempty"`
	Sort   *float64 `json:"sort,omitempty"`
}
