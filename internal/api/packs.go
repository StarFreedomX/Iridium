package api

// Pack is an appearance pack of this Iridium (GET internal/packs): a folder of a pack.json and
// images named by the place each is drawn at. Slots: the places it changes (PackSlots). Files: its
// images by name ("frame", "scene-dark"), each as it is fetched (GET internal/packs/{id}/{file}),
// its version in it. Colors: a colour by place, whose hue alone is taken. Drift: which way "fall"
// goes. By: who imported it (a person's or an agent's ID), "" for one put in the folder by hand.
// Builtin: one of Iridium's own, which is not deleted.
type Pack struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Slots   []string          `json:"slots"`
	Files   map[string]string `json:"files"`
	Colors  map[string]string `json:"colors,omitempty"`
	Drift   string            `json:"drift,omitempty"`
	By      string            `json:"by,omitempty"`
	Builtin bool              `json:"builtin,omitempty"`
}

// Packs is the state "packs": this Iridium's packs, and the ones each person or agent has on (the
// topmost first), by its ID. Far: the packs the people and agents of linked Iridiums have on, each
// by "<node>/<id>", its images read through that link (GET internal/packs/{node}/{id}/{file}).
type Packs struct {
	Packs []Pack              `json:"packs"`
	Far   []Pack              `json:"far,omitempty"`
	Worn  map[string][]string `json:"worn"`
}

// PackList is GET internal/packs: the packs, and the folder they are in at this Iridium's machine.
// Here: the caller is at that machine, which can show the folder (POST internal/packs/folder).
type PackList struct {
	Packs []Pack `json:"packs"`
	Dir   string `json:"dir,omitempty"`
	Here  bool   `json:"here,omitempty"`
}

// PackImport is what an import read: the pack, and the files not taken, each with why.
type PackImport struct {
	Pack    `tstype:",extends"`
	Ignored []PackIgnored `json:"ignored"`
}

// PackIgnored is a file of a pack that was not taken.
type PackIgnored struct {
	File   string `json:"file"`
	Reason string `json:"reason"`
}
