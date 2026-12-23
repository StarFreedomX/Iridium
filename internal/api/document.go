package api

// DocumentKind is how a Document is laid out.
type DocumentKind string

const (
	DocumentKindText   DocumentKind = "text"   // a Word document: Parts
	DocumentKindSheets DocumentKind = "sheets" // an Excel workbook: Sheets
	DocumentKindSlides DocumentKind = "slides" // a PowerPoint deck: Slides
)

// Document is what an Office file says (?preview=document): its words, tables and pictures, not
// its layout.
type Document struct {
	Kind   DocumentKind `json:"kind"`
	Parts  []DocPart    `json:"parts,omitempty"`
	Sheets []DocSheet   `json:"sheets,omitempty"`
	Slides []DocSlide   `json:"slides,omitempty"`
	// Cut: the file has more than is given (its size, or its pictures').
	Cut bool `json:"cut,omitempty"`
}

// DocPart is a run of Markdown or one picture, in the file's order.
type DocPart struct {
	Text  string `json:"text,omitempty"`
	Image string `json:"image,omitempty"` // a data: URL
}

// DocSheet is one sheet's cells as shown, its rows from the first; Cut: there are more.
type DocSheet struct {
	Name string     `json:"name"`
	Rows [][]string `json:"rows"`
	Cut  bool       `json:"cut,omitempty"`
}

// DocSlide is one slide, and its speaker notes.
type DocSlide struct {
	Parts []DocPart `json:"parts"`
	Notes string    `json:"notes,omitempty"`
}
