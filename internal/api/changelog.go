package api

// Release is one version's changelog (changelog/<version>.md, docs/changelog.md): what changed,
// in each language, one entry of each for each change, in the same order.
type Release struct {
	Version string  `json:"version"`
	Zh      []Entry `json:"zh"`
	En      []Entry `json:"en"`
}

// Entry is one change: Kind one of "added", "changed", "fixed", "removed"; Text what changed.
type Entry struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}
