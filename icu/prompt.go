package icu

// What a model reads of the icu tool. The standalone MCP server and Iridium's own tools
// share it; the commands and options in full are cli's usage, which the script help prints.
const (
	ToolText = "See and operate app windows on macOS, Windows or Linux. A script of one or more lines runs in one go; it returns text and the last picture. windows lists the windows; shot --window ID shows one with marks (A1, E12) to act on. Input goes to that window alone, in the background, covered or not: the person's mouse, keyboard and front app stay as they are, so no app has to be brought to the front. Judge an action by the picture: changed=false also comes of a small change, and with covered=true or onscreen=false of an app that has stopped drawing."

	ScriptText = "One command a line: windows, shot, zoom, click, hover, drag, down, move, up, scroll, type, key, wait, sleep, status, display; help prints them all with their options. E.g. shot --window 42 | click E12 | click E12+20,-5 | click 640,480 (picture pixel) | click E12 --double | drag E3 B7 | scroll E -5 (down) | type \"text\" | key mod+a (mod: cmd on macOS, else ctrl) | sleep 2. A mark is one of the picture last returned, in every line."
)
