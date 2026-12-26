package passthrough

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/kumoSleeping/iridium/icu"
	"github.com/kumoSleeping/iridium/internal/ipo"
)

// Server names the internal stdio tool provider.
const Server = "ir"

// ToolICU is the internal tool name for visual computer use backed by ir-cu.
const ToolICU = "icu"

// ToolIPO is the internal tool name for Android phone viewing and control.
const ToolIPO = "ipo"

// ToolDocument reads what an agent's own file tool may not: Office files and PDF.
const ToolDocument = "read_document"

// NativeTools are ir's tools for an agent whose own read, edit and write take /@ir/ paths.
var NativeTools = []string{ToolICU, ToolIPO, ToolDocument}

// ToolSee is the historical internal tool name retained for transcript display.
const ToolSee = "see"

// ToolsFingerprint identifies the MCP/plugin tool contract for driver ToolsHash checks.
func ToolsFingerprint() string {
	b, _ := json.Marshal(tools())
	return Hash(b)
}

// ServerTool maps an internal passthrough server+tool pair back to its tool name.
func ServerTool(server, tool string) (string, bool) {
	if server == Server && isKnownTool(tool) {
		return tool, true
	}
	return "", false
}

// CanonicalTool strips a host-prefixed internal passthrough tool name (mcp__ir__* or mcp_ir_*)
// back to its tool name.
func CanonicalTool(name string) (string, bool) {
	for _, pre := range []string{"mcp__" + Server + "__", "mcp_" + Server + "_"} {
		if tool, ok := strings.CutPrefix(name, pre); ok && isKnownTool(tool) {
			return tool, true
		}
	}
	return "", false
}

// DisplayTool preserves names from other servers and built-in tools.
func DisplayTool(name string) string {
	if n, ok := CanonicalTool(name); ok {
		return n
	}
	return name
}

func isFileOp(tool string) bool {
	return tool == "read" || tool == "edit" || tool == "write"
}

func isMCPTool(tool string) bool {
	return isFileOp(tool) || tool == ToolICU || tool == ToolIPO || tool == ToolDocument
}

// isKnownTool includes historical tools (see/ir_code) so older transcripts keep rendering cleanly.
func isKnownTool(tool string) bool {
	return isMCPTool(tool) || tool == ToolSee || tool == ToolCode
}

type object = map[string]any

func tools() []object {
	const remotePath = "/@ir/host@<node>/<path> or /@ir/<name>@<node>/<path>"
	field := func(kind string) object { return object{"type": kind} }
	fileSpec := func(name, description string, props object, required ...string) object {
		props["file_path"] = object{"type": "string", "description": remotePath}
		return object{"name": name, "description": description, "inputSchema": object{
			"type": "object", "additionalProperties": false, "properties": props, "required": append([]string{"file_path"}, required...),
		}}
	}
	icuSpec := object{
		"name":        ToolICU,
		"description": icu.ToolText + " For Android phones, use ipo.",
		"inputSchema": object{
			"type":                 "object",
			"additionalProperties": false,
			"properties": object{
				"script":   object{"type": "string", "description": icu.ScriptText},
				"computer": object{"type": "string", "description": "Whose screen: host@<node>, a linked node's host, or <name>@<node>, a computer connection with Computer Use on; omitted, this computer"},
				"image":    object{"type": "boolean", "default": true, "description": "return the picture (default true)"},
				"session":  object{"type": "string", "description": "session name (default \"default\")"},
				"no_zones": object{"type": "boolean", "description": "flat numeric marks 1..N instead of A-F zones"},
				"force":    object{"type": "boolean", "description": "act even if the target has moved or changed since the picture"},
			},
			"required": []string{"script"},
		},
	}
	return []object{
		fileSpec("read",
			"Read a remote /@ir/ text or image file. Optional 1-based line offset and line limit.",
			object{"offset": field("integer"), "limit": field("integer")}),
		fileSpec("edit",
			"Replace exact text in a remote /@ir/ file read earlier. old_string must be unique unless replace_all is true.",
			object{"old_string": field("string"), "new_string": field("string"), "replace_all": field("boolean")}, "old_string", "new_string"),
		fileSpec("write",
			"Create or overwrite a remote /@ir/ file. Read existing files first. Creates parent directories.",
			object{"content": field("string")}, "content"),
		object{
			"name":        ToolDocument,
			"description": "Read a Word (.docx), Excel (.xlsx), PowerPoint (.pptx) or PDF file, on this computer or at a remote /@ir/ path. Use it when your own file tool cannot open one. Returns text and tables with the pictures; a PDF page by page, as text and page images.",
			"inputSchema": object{
				"type":                 "object",
				"additionalProperties": false,
				"properties": object{
					"file_path": object{"type": "string", "description": "Absolute path, or " + remotePath},
					"pages":     object{"type": "string", "description": "PDF pages, e.g. \"3\" or \"6-10\"; at most 10 a call (default the first 5)"},
					"offset":    object{"type": "integer", "description": "Office files: 1-based line to start at"},
					"limit":     object{"type": "integer", "description": "Office files: most lines returned"},
				},
				"required": []string{"file_path"},
			},
		},
		icuSpec,
		object{
			"name":        ToolIPO,
			"description": ipo.ToolText,
			"inputSchema": object{
				"type":                 "object",
				"additionalProperties": false,
				"properties": object{
					"phone":    object{"type": "string", "description": "Android phone: <name>@<node>"},
					"script":   object{"type": "string", "description": ipo.ScriptText},
					"image":    object{"type": "boolean", "default": true, "description": "return the picture (default true)"},
					"session":  object{"type": "string", "description": "session name (default \"default\")"},
					"no_zones": object{"type": "boolean", "description": "return picture without grid and zone marks"},
					"force":    object{"type": "boolean", "description": "act even if the target patch or focused window changed (never overrides app switch, rotation, lockscreen, or FLAG_SECURE)"},
				},
				"required": []string{"phone", "script"},
			},
		},
	}
}

func toolsFor(only []string) []object {
	catalog := tools()
	if len(only) != 0 {
		catalog = slices.DeleteFunc(catalog, func(t object) bool { return !slices.Contains(only, t["name"].(string)) })
	}
	return catalog
}

type rpcRequest struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params struct {
		Version string          `json:"protocolVersion"`
		Name    string          `json:"name"`
		Args    json.RawMessage `json:"arguments"`
	} `json:"params"`
}

type MCP struct {
	Only []string
}

// Serve runs a stdio MCP server exposing remote read/edit/write, read_document and icu (filtered by Only when set).
func (m MCP) Serve(in io.Reader, out io.Writer, run func(Request) (Result, error)) error {
	only := m.Only
	catalog := toolsFor(only)
	sc := bufio.NewScanner(in)
	sc.Buffer(nil, 8<<20)
	send := json.NewEncoder(out)
	for sc.Scan() {
		var req rpcRequest
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			if err := send.Encode(object{"jsonrpc": "2.0", "id": nil, "error": object{"code": -32700, "message": "parse error"}}); err != nil {
				return err
			}
			continue
		}
		if len(req.ID) == 0 {
			continue
		}
		reply := object{"jsonrpc": "2.0", "id": req.ID}
		switch req.Method {
		case "initialize":
			reply["result"] = object{"protocolVersion": req.Params.Version, "capabilities": object{"tools": object{}}, "serverInfo": object{"name": "iridium", "version": "1"}}
		case "ping":
			reply["result"] = object{}
		case "tools/list":
			reply["result"] = object{"tools": catalog}
		case "tools/call":
			res, err := CallTool(req.Params.Name, req.Params.Args, run, only)
			reply["result"] = ToolResponse(res, err)
		default:
			reply["error"] = object{"code": -32601, "message": "method not found"}
		}
		if err := send.Encode(reply); err != nil {
			return err
		}
	}
	return sc.Err()
}

// ToolResponse formats a tool execution result into MCP/plugin content blocks.
func ToolResponse(res Result, err error) object {
	content := res.Content
	if content == nil && err == nil {
		if res.Text != "" || res.Image == "" {
			content = append(content, TextBlock(res.Text))
		}
		if res.Image != "" {
			_, data, _ := strings.Cut(res.Image, ",")
			content = append(content, Block{Type: "image", MIME: res.MIME, Data: data})
		}
	}
	if err != nil {
		content = append(content, TextBlock(err.Error()))
	}
	out := object{"content": content}
	if err != nil {
		out["isError"] = true
	}
	return out
}

type toolArgs struct {
	FilePath   string  `json:"file_path,omitempty"`
	Pages      string  `json:"pages,omitempty"`
	Offset     int     `json:"offset,omitempty"`
	Limit      int     `json:"limit,omitempty"`
	OldString  string  `json:"old_string,omitempty"`
	NewString  *string `json:"new_string,omitempty"`
	ReplaceAll bool    `json:"replace_all,omitempty"`
	Content    *string `json:"content,omitempty"`
	Computer   string  `json:"computer,omitempty"`
	Phone      string  `json:"phone,omitempty"`
	Script     string  `json:"script,omitempty"`
	Image      *bool   `json:"image,omitempty"`
	Session    string  `json:"session,omitempty"`
	NoZones    bool    `json:"no_zones,omitempty"`
	Force      bool    `json:"force,omitempty"`
}

// CallTool validates and dispatches a remote file (read/edit/write) or icu tool invocation from MCP or a native plugin.
func CallTool(name string, rawArgs json.RawMessage, run func(Request) (Result, error), only []string) (Result, error) {
	if !isMCPTool(name) || len(only) > 0 && !slices.Contains(only, name) {
		return Result{}, errors.New("unknown tool")
	}
	var a toolArgs
	if len(rawArgs) > 0 {
		if err := json.Unmarshal(rawArgs, &a); err != nil {
			return Result{}, err
		}
	}
	if isFileOp(name) {
		return run(Request{
			Op:     name,
			Path:   a.FilePath,
			Offset: a.Offset,
			Limit:  a.Limit,
			Old:    a.OldString,
			New:    a.NewString,
			All:    a.ReplaceAll,
			Text:   a.Content,
		})
	}
	if name == ToolDocument {
		return run(Request{Op: name, Path: a.FilePath, Pages: a.Pages, Offset: a.Offset, Limit: a.Limit})
	}
	noImage := a.Image != nil && !*a.Image
	if name == ToolIPO {
		return run(Request{
			Op:      name,
			Phone:   a.Phone,
			Script:  a.Script,
			NoImage: noImage,
			Session: a.Session,
			NoZones: a.NoZones,
			Force:   a.Force,
		})
	}
	return run(Request{
		Op:       name,
		Computer: a.Computer,
		Script:   a.Script,
		NoImage:  noImage,
		Session:  a.Session,
		NoZones:  a.NoZones,
		Force:    a.Force,
	})
}
