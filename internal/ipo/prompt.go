package ipo

const (
	// ToolText stays concise because it is present in every agent context.
	ToolText = "View and operate added Android phones (for computers, use icu; GET internal/phones lists usable <name>@<node> targets). Takes over the phone screen while running; stops immediately if a human touches the phone or the foreground app changes."
	// ScriptText describes all 15 commands and target syntax.
	ScriptText = "One command a line (no wait/sleep; actions auto-wait for settle): shot | zoom <A..F|C4|U3|x,y,w,h> [--size N] | ui | tap <target> [--double] | hold <target> [--ms N] | swipe <from> <to> [--ms N] | scroll <target> <steps> (negative scrolls down to see more, e.g. -5) | type [--paste] <text> (supports Chinese/UTF-8 via clipboard paste and ASCII via key input) | back | home | recents | key <enter|tab|space|backspace|del|escape|up|down|left|right|page_up|page_down|back|home|recents|search|volume_up|volume_down|volume_mute> | wake (lights screen without unlocking) | apps [filter] | open <package>. Target: mark C4, UI U3, or pixel x,y from last image."
)
