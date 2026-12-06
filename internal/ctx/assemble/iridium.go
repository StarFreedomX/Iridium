package assemble

import (
	"math/rand/v2"
	"strings"
	"unicode"

	"github.com/kumoSleeping/iridium/internal/prompts"
)

// Iridium is what Iridium's words (<iridium>) say to a session's agent this time (docs/inputs.md
// "三种话"): what changed since its ledger, what it is to do, what happened. The middle layer
// chooses them (the ledger); here they are written.
type Iridium struct {
	Changed []Changed
	// TodoName: it has no name and is asked to choose one; Letters, what it might begin with
	// (NameLetters).
	TodoName bool
	Letters  []string
	// Events: lines of what happened (Event), in order.
	Events []string
}

// Changed is a change told: why (one formal line), and what it is now ("" none).
type Changed struct {
	Reason string
	Text   string
}

// Empty: nothing to say.
func (w Iridium) Empty() bool { return len(w.Changed) == 0 && !w.TodoName && len(w.Events) == 0 }

// IridiumPart is w written: <iridium> with its sections changed, todo and events; an empty part
// for nothing to say.
func IridiumPart(w Iridium) Part {
	if w.Empty() {
		return Part{Kind: KindIridium}
	}
	p := Part{Kind: KindIridium, Open: "<iridium>", Close: "</iridium>"}
	var changed []string
	for _, c := range w.Changed {
		changed = append(changed, prompts.Must("changed", c))
	}
	p.Sections = append(p.Sections, Section{Name: "changed", Text: strings.Join(changed, "\n")})
	if w.TodoName {
		p.Sections = append(p.Sections, Section{Name: "todo", Text: prompts.Must("todo-name", w.Letters)})
	}
	p.Sections = append(p.Sections, Section{Name: "events", Text: strings.Join(w.Events, "\n")})
	return p
}

// PromptChanged is what tells a session the system prompt's section changed since it was given
// one: the reasons of its changes (prompts/changes.json), the section as it is now.
func PromptChanged(s Self, cs []prompts.Change) []Changed {
	var out []Changed
	at := map[string]int{}
	for _, c := range cs {
		if i, ok := at[c.Section]; ok {
			out[i].Reason += "; " + c.Reason
			continue
		}
		at[c.Section] = len(out)
		out = append(out, Changed{Reason: c.Reason, Text: s.Section(c.Section)})
	}
	return out
}

// The changes a person made, as a <changed> tells them: why, and the section now where it has one.
func ChangedName(name string) Changed { return Changed{Reason: prompts.Must("changed-name", name)} }
func ChangedModel(m string) Changed   { return Changed{Reason: prompts.Must("changed-model", m)} }
func ChangedMode(m string) Changed    { return Changed{Reason: prompts.Must("changed-mode", m)} }
func ChangedPersona(s Self) Changed {
	return Changed{Reason: prompts.Must("changed-persona", nil), Text: s.Section("role")}
}
func ChangedMemory(s Self) Changed {
	return Changed{Reason: prompts.Must("changed-memory", nil), Text: s.Section("memory")}
}

// SecretStored is the event of a credential a person stored from the composer (its draft then
// says {{NAME}} in the value's place; kumo, 2026-12-01): its name, what shows of its value
// (glimpse, never the value), its note, how to use it.
func SecretStored(name, glimpse, note string) string {
	if note = oneLine(note); note != "" {
		note = " — " + note
	}
	return prompts.Must("event-secret", map[string]string{"Name": name, "Glimpse": glimpse, "Note": note, "Placeholder": "{{" + name + "}}"})
}

// Silent is the event told the agent that started another (nick): that one was called in channel
// (its name) for message seq and its turn ended with nothing said there.
func Silent(nick, channel string, seq int64) string {
	return prompts.Must("event-silent", map[string]any{"Nick": nick, "Channel": channel, "Seq": seq})
}

// PlainAt is the event told an agent whose reply in channel wrote names as plain @ text, which
// calls no one.
func PlainAt(channel string, names []string) string {
	for i, n := range names {
		names[i] = "@" + n
	}
	return prompts.Must("event-plain-at", map[string]string{"Channel": channel, "Names": strings.Join(names, ", ")})
}

// NameTaken is the event told an agent given a name in channel ch (its name, id) because other
// goes by its own name there: it goes by nick there, and how to choose another.
func NameTaken(chName, ch, other, name, nick string) string {
	return prompts.Must("event-name-taken", map[string]string{"Channel": chName, "ID": ch, "Other": other, "Name": name, "Nick": nick})
}

// QuotaBack is the event of the agent's quota come back, its work in channel to go on with.
func QuotaBack(channel string) string { return prompts.Must("event-quota", channel) }

// Resumed is the event of Iridium restarted while the agent worked for channel.
func Resumed(channel string) string { return prompts.Must("event-resumed", channel) }

// Latest is the number of the system prompt's last change (prompts/changes.json): what one made
// now has.
func Latest() int { return prompts.Latest() }

// ChangedSince are the changes of the system prompt of s after change n, its sections it has.
func ChangedSince(s Self, n int) []Changed { return PromptChanged(s, prompts.Since(n, s.Has)) }

// nameStarts are the letters a name is asked to begin with: not Q or X, which few names do.
const nameStarts = "ABCDEFGHIJKLMNOPRSTUVWYZ"

// NameLetters are three letters, at random, a name to be chosen might begin with: of those the
// recent names (the latest 20 chosen here) begin with least, none if it can. Told only to be
// distinctive, agents took the same famous characters' names, session after session (kumo,
// 2026-12-07: keep the anime style, but each time a letter the latest names left free).
func NameLetters(recent []string) []string {
	used := map[rune]int{}
	for _, n := range recent {
		for _, r := range n {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				used[unicode.ToUpper(r)]++
				break
			}
		}
	}
	var out []string
	for least := 0; len(out) == 0; least++ {
		for _, r := range nameStarts {
			if used[r] == least {
				out = append(out, string(r))
			}
		}
	}
	rand.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out[:min(3, len(out))]
}
