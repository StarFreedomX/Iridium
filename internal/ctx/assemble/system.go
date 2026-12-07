package assemble

import (
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/prompts"
)

// SystemMax is the most characters a system prompt has without its memory (docs/inputs.md):
// past it, the role's words are cut. MemoryMax is the memory's own room: past it, the oldest
// memories give way (told as more). Apart since 2026-12-07 (kumo: remember is a tool; at most a
// note had room left under 3000 with the rest).
const (
	SystemMax = 3000
	MemoryMax = 1000
)

// Self is what a hosted agent's system prompt is made of (docs/inputs.md "三种话"): who it is,
// where its driver runs, what it has, its role's words and what it chose to remember.
type Self struct {
	// Session: its session's id; Name: the name it chose ("" none yet; docs/channels.md "称呼").
	Session, Name string
	// Ir: the Iridium that runs it, by name; Machine: the computer its driver runs at, OS that
	// computer's system ("linux", "darwin", "windows"), Dir its driver directory.
	Ir, Machine, OS, Dir string
	// Lang: the user's language as the web settings set it ("zh", "en"; "" not known).
	Lang string
	// Remote: at another machine than Iridium's own (an executor's); IR: it has ir; Auto: its agent
	// has Claude's auto mode, whose classifier may deny a step.
	Remote, IR, Auto bool
	// Persona: its role's words, as written ("" none). Memory: the latest of what it chose to
	// remember, latest first; More: how many more there are.
	Persona string
	Memory  []Memory
	More    int
	Zone    *time.Location
}

// Memory is one thing remembered: when (ms), where it is from, the words.
type Memory struct {
	At   int64
	From string
	Text string
}

// SystemSections are the system prompt's sections, in order.
var SystemSections = []string{"self", "glossary", "rules", "ir", "role", "memory"}

// Has: the system prompt of s has section name.
func (s Self) Has(name string) bool {
	switch name {
	case "ir":
		return s.IR
	case "role":
		return s.Persona != ""
	case "memory":
		return len(s.Memory) > 0
	}
	return true
}

var systems = map[string]string{"linux": "Linux", "darwin": "macOS", "windows": "Windows"}
var languages = map[string]string{"zh": "Chinese", "en": "English"}

// view is s as the templates read it.
type view struct {
	Self
	Language string
	Memory   []memoryView
}

type memoryView struct{ Date, From, Text string }

func (s Self) view() view {
	v := view{Self: s, Language: languages[s.Lang]}
	if o := systems[s.OS]; o != "" {
		v.OS = o
	}
	zone := s.Zone
	if zone == nil {
		zone = time.UTC
	}
	for _, m := range s.Memory {
		// To the day, so that the prompt changes only when something happened (an agent's cache
		// holds over a restart).
		v.Memory = append(v.Memory, memoryView{Date: time.UnixMilli(m.At).In(zone).Format("2006-01-02"), From: m.From, Text: oneLine(m.Text)})
	}
	return v
}

// Section is section name of the system prompt of s ("" where s has none).
func (s Self) Section(name string) string {
	if !s.Has(name) {
		return ""
	}
	return prompts.Must(name, s.view())
}

// System is the system prompt of s, made at each start of its agent's process: its memory at
// most MemoryMax characters, the oldest left out first (told as more); the rest at most
// SystemMax, the role's words cut.
func System(s Self) Injection {
	for len(s.Memory) > 0 && Chars(s.Section("memory")) > MemoryMax {
		s.Memory = s.Memory[:len(s.Memory)-1]
		s.More++
	}
	for {
		in := systemOf(s)
		n := Chars(in.String()) - Chars(s.Section("memory"))
		if n <= SystemMax || s.Persona == "" {
			return in
		}
		r := []rune(s.Persona)
		s.Persona = string(r[:max(0, len(r)-(n-SystemMax)-1)]) + "…"
		if len(r) <= 1 {
			s.Persona = ""
		}
	}
}

func systemOf(s Self) Injection {
	p := Part{Kind: KindSystem}
	for _, name := range SystemSections {
		p.Sections = append(p.Sections, Section{Name: name, Text: s.Section(name)})
	}
	p.Open, p.Close = "", ""
	// Each section on its own lines.
	var keep []Section
	for _, sec := range p.Sections {
		if sec.Text != "" {
			sec.Text += "\n"
			keep = append(keep, sec)
		}
	}
	p.Sections = keep
	return Of(p)
}

// oneLine is s with its runs of space and newlines one space.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
