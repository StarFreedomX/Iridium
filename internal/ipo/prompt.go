package ipo

// ToolText is the concise MCP tool description for ipo (read-only Step 2).
const ToolText = `View the screen of an added Android phone (read-only for now; for computers use icu).
Each phone runs one viewing request at a time.
Commands (one per line, # for comments):
- shot: capture the screen after waiting for motion to settle (shows color-coded zones A-F and marks)
- zoom <A..F | label like C4 or U3 | x,y,w,h> [--size N]: zoom into the last cached shot without recapturing (default box 640px)
- ui: read the accessibility node tree (5s timeout, password fields redacted, assigns U1..Un labels)`
