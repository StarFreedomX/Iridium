package session

import "github.com/kumoSleeping/iridium/internal/ctx/assemble"

// What the tests name of Iridium's words for agents, as the assembly layer makes them.

// SystemPrompt is the system prompt of a session hosted here.
func SystemPrompt(lang string) string {
	return assemble.System(assemble.Self{Session: "s1", Name: "agent", Lang: lang, IR: true}).String()
}
