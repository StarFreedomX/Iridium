package ipo

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/ipo/imgutil"
)

var (
	boundsPattern = regexp.MustCompile(`^\[(-?\d+),(-?\d+)\]\[(-?\d+),(-?\d+)\]$`)
	wmSizePattern = regexp.MustCompile(`(\d+)x(\d+)`)
)

type uiNode struct {
	Label string
	Rect  image.Rectangle // original screen coordinates
	Line  string
}

type uiDumpResult struct {
	Nodes   []uiNode
	OrigW   int
	OrigH   int
	Meta    screenMeta
	RefJPEG []byte
	RefOutW int
	RefOutH int
}

type xmlNode struct {
	Text       string    `xml:"text,attr"`
	ResourceID string    `xml:"resource-id,attr"`
	Class      string    `xml:"class,attr"`
	Desc       string    `xml:"content-desc,attr"`
	Clickable  string    `xml:"clickable,attr"`
	Checkable  string    `xml:"checkable,attr"`
	Checked    string    `xml:"checked,attr"`
	Enabled    string    `xml:"enabled,attr"`
	Focusable  string    `xml:"focusable,attr"`
	Focused    string    `xml:"focused,attr"`
	Password   string    `xml:"password,attr"`
	Scrollable string    `xml:"scrollable,attr"`
	Selected   string    `xml:"selected,attr"`
	Bounds     string    `xml:"bounds,attr"`
	Children   []xmlNode `xml:"node"`
}

type uiDump struct {
	Nodes []xmlNode `xml:"node"`
}

func (e *Engine) dumpUI(ctx context.Context, t Target, r Runner) (uiDumpResult, error) {
	if err := validateSerial(t.Serial); err != nil {
		return uiDumpResult{}, err
	}
	refSnapShell := `
echo "IPO_UI_PNG_IMG"
screencap -p | base64
`
	if !e.shouldSkipHelper(t.ID, time.Now()) {
		if arch := e.cachedABI(t.ID); arch != "" {
			if _, fullHash, hash16, ok := e.embeddedHelper(arch); ok {
				dest := helperDir + "/" + helperPrefix + hash16
				refSnapShell = fmt.Sprintf(`
H=%s
if [ -x "$H" ] && [ "$(sha256sum "$H" 2>/dev/null | cut -d' ' -f1)" = "%s" ]; then
  UOUT=$("$H" -w 1080 -q 80 -no-marks 2>/dev/null)
  if [ $? -eq 0 ] && [ -n "$UOUT" ]; then
    echo "IPO_UI_HELPER_IMG"
    echo "$UOUT"
    exit 0
  fi
fi
echo "IPO_UI_PNG_IMG"
screencap -p | base64
`, dest, fullHash)
			}
		}
	}
	script := screenCheckShell + `
disp=$(dumpsys window displays 2>/dev/null | grep -oE 'cur=[0-9]+x[0-9]+' | head -n 1)
[ -n "$disp" ] && echo "IPO_UI_SIZE:$disp"
TMP=/data/local/tmp/.iridium-ipo-ui-$$.xml
rm -f "$TMP"
timeout 5 uiautomator dump "$TMP" >/dev/null 2>&1
rc=$?
if [ "$rc" -eq 124 ]; then
  rm -f "$TMP"
  echo "IPO_UI_TIMEOUT"
  exit 0
fi
if [ "$rc" -ne 0 ] || [ ! -s "$TMP" ]; then
  rm -f "$TMP"
  echo "IPO_UI_FAIL:$rc"
  exit 0
fi
echo "IPO_UI_START"
cat "$TMP"
rm -f "$TMP"
` + refSnapShell
	cctx, cancel := withADBTimeout(ctx, uiCmdTimeout)
	out, err := r.Run(cctx, t.ADBPath, "-s", t.Serial, "shell", shellCmd(script))
	cancel()
	if err != nil {
		return uiDumpResult{}, classifyADBError(ctx, t, r, out, err)
	}
	rest, meta, stateErr := parseScreenMeta(out)
	if stateErr != nil {
		return uiDumpResult{}, stateErr
	}
	trimmed := strings.TrimSpace(rest)
	if strings.Contains(trimmed, "IPO_UI_TIMEOUT") {
		return uiDumpResult{Meta: meta}, fmt.Errorf("画面一直在动，无法在 5 秒内读取界面控件树，请改用 shot 查看画面")
	}
	if i := strings.Index(trimmed, "IPO_UI_FAIL:"); i >= 0 {
		code := strings.TrimSpace(strings.Split(trimmed[i+len("IPO_UI_FAIL:"):], "\n")[0])
		return uiDumpResult{Meta: meta}, fmt.Errorf("读取界面控件树失败（%s），请改用 shot 查看画面", code)
	}
	before, afterStart, ok := strings.Cut(rest, "IPO_UI_START")
	if !ok {
		return uiDumpResult{Meta: meta}, fmt.Errorf("界面控件树输出不完整")
	}
	xmlText := afterStart
	var refJPEG []byte
	var refOutW, refOutH int
	if x, imgPart, found := strings.Cut(afterStart, "IPO_UI_HELPER_IMG"); found {
		xmlText = x
		refJPEG, refOutW, refOutH = decodeUIHelperRef(imgPart)
	} else if x, imgPart, found := strings.Cut(afterStart, "IPO_UI_PNG_IMG"); found {
		xmlText = x
		refJPEG, refOutW, refOutH = decodeUIPNGRef(imgPart)
	}
	origW, origH := parseWMSize(before)
	if origW <= 0 || origH <= 0 {
		origW, origH = meta.CurW, meta.CurH
	}
	nodes, rootW, rootH, err := parseUIXMLWithSize(xmlText)
	if err != nil {
		return uiDumpResult{Meta: meta}, fmt.Errorf("解析界面控件树失败: %w", err)
	}
	if rootW > 0 && rootH > 0 && (origW <= 0 || origH <= 0 || !sameOrientation(origW, origH, rootW, rootH)) {
		origW, origH = rootW, rootH
	}
	return uiDumpResult{Nodes: nodes, OrigW: origW, OrigH: origH, Meta: meta, RefJPEG: refJPEG, RefOutW: refOutW, RefOutH: refOutH}, nil
}

func parseWMSize(header string) (int, int) {
	for _, ln := range strings.Split(header, "\n") {
		ln = strings.TrimSpace(ln)
		if !strings.HasPrefix(ln, "IPO_UI_SIZE:") {
			continue
		}
		m := wmSizePattern.FindStringSubmatch(ln)
		if len(m) == 3 {
			w, _ := strconv.Atoi(m[1])
			h, _ := strconv.Atoi(m[2])
			if w > 0 && h > 0 {
				return w, h
			}
		}
	}
	return 0, 0
}

// ParseUIXML parses uiautomator XML into flat labeled nodes, redacting text on any
// node with password="true" so entered password characters are never exposed.
func ParseUIXML(xmlText string) ([]uiNode, error) {
	nodes, _, _, err := parseUIXMLWithSize(xmlText)
	return nodes, err
}

func parseUIXMLWithSize(xmlText string) ([]uiNode, int, int, error) {
	var doc uiDump
	if err := xml.Unmarshal([]byte(strings.TrimSpace(xmlText)), &doc); err != nil {
		return nil, 0, 0, err
	}
	var out []uiNode
	var maxW, maxH int
	var walk func(n xmlNode)
	walk = func(n xmlNode) {
		rect, ok := parseBounds(n.Bounds)
		if ok {
			if rect.Max.X > maxW {
				maxW = rect.Max.X
			}
			if rect.Max.Y > maxH {
				maxH = rect.Max.Y
			}
		}
		isPwd := strings.EqualFold(n.Password, "true")
		text := n.Text
		if isPwd {
			text = "[password]"
		}
		desc := n.Desc
		resID := n.ResourceID
		if i := strings.IndexByte(resID, '/'); i >= 0 {
			resID = resID[i+1:]
		}
		cls := n.Class
		if i := strings.LastIndexByte(cls, '.'); i >= 0 {
			cls = cls[i+1:]
		}
		interesting := text != "" || desc != "" || resID != "" ||
			strings.EqualFold(n.Clickable, "true") ||
			strings.EqualFold(n.Scrollable, "true") ||
			strings.EqualFold(n.Checkable, "true") ||
			isPwd
		if ok && interesting && !rect.Empty() {
			label := fmt.Sprintf("U%d", len(out)+1)
			out = append(out, uiNode{
				Label: label,
				Rect:  rect,
				Line:  formatUILine(label, cls, text, desc, resID, n, isPwd, rect),
			})
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	for _, root := range doc.Nodes {
		walk(root)
	}
	return out, maxW, maxH, nil
}

func formatUILine(label, cls, text, desc, resID string, n xmlNode, isPwd bool, rect image.Rectangle) string {
	var b strings.Builder
	b.WriteString(label)
	b.WriteByte(' ')
	if cls != "" {
		b.WriteString(cls)
	} else {
		b.WriteString("Node")
	}
	if text != "" {
		fmt.Fprintf(&b, " text=%q", truncateRunes(text, 80))
	}
	if desc != "" {
		fmt.Fprintf(&b, " desc=%q", truncateRunes(desc, 60))
	}
	if resID != "" {
		fmt.Fprintf(&b, " id=%s", resID)
	}
	var flags []string
	if strings.EqualFold(n.Clickable, "true") {
		flags = append(flags, "click")
	}
	if strings.EqualFold(n.Scrollable, "true") {
		flags = append(flags, "scroll")
	}
	if strings.EqualFold(n.Checkable, "true") {
		if strings.EqualFold(n.Checked, "true") {
			flags = append(flags, "checked")
		} else {
			flags = append(flags, "checkable")
		}
	}
	if strings.EqualFold(n.Selected, "true") {
		flags = append(flags, "selected")
	}
	if isPwd {
		flags = append(flags, "password")
	}
	if strings.EqualFold(n.Enabled, "false") {
		flags = append(flags, "disabled")
	}
	if len(flags) > 0 {
		fmt.Fprintf(&b, " [%s]", strings.Join(flags, ","))
	}
	cx := (rect.Min.X + rect.Max.X) / 2
	cy := (rect.Min.Y + rect.Max.Y) / 2
	fmt.Fprintf(&b, " (%d,%d %dx%d)", cx, cy, rect.Dx(), rect.Dy())
	return b.String()
}

// scaleUINodes maps UI rectangles and printed coordinates to the same max-1080-wide space as shot.
func scaleUINodes(nodes []uiNode, origW, origH, targetW, targetH int) ([]uiNode, map[string]image.Rectangle) {
	if len(nodes) == 0 {
		return nil, nil
	}
	if targetW <= 0 || targetH <= 0 {
		if origW > 1080 && origH > 0 {
			targetW = 1080
			targetH = max(1, origH*1080/origW)
		} else {
			targetW, targetH = origW, origH
		}
	}
	scaledMap := make(map[string]image.Rectangle, len(nodes))
	out := make([]uiNode, len(nodes))
	for i, n := range nodes {
		r := n.Rect
		line := n.Line
		if origW > 0 && origH > 0 && targetW > 0 && targetH > 0 && (targetW != origW || targetH != origH) {
			if sr := imgutil.ScaleRects([]image.Rectangle{r}, origW, origH, targetW, targetH); len(sr) > 0 {
				r = sr[0]
				if idx := strings.LastIndex(line, " ("); idx >= 0 {
					cx := (r.Min.X + r.Max.X) / 2
					cy := (r.Min.Y + r.Max.Y) / 2
					line = fmt.Sprintf("%s (%d,%d %dx%d)", line[:idx], cx, cy, r.Dx(), r.Dy())
				}
			}
		}
		scaledMap[n.Label] = r
		out[i] = uiNode{Label: n.Label, Rect: r, Line: line}
	}
	return out, scaledMap
}

func parseBounds(s string) (image.Rectangle, bool) {
	m := boundsPattern.FindStringSubmatch(strings.TrimSpace(s))
	if len(m) != 5 {
		return image.Rectangle{}, false
	}
	x0, _ := strconv.Atoi(m[1])
	y0, _ := strconv.Atoi(m[2])
	x1, _ := strconv.Atoi(m[3])
	y1, _ := strconv.Atoi(m[4])
	if x1 <= x0 || y1 <= y0 {
		return image.Rectangle{}, false
	}
	return image.Rect(x0, y0, x1, y1), true
}

func truncateRunes(s string, maxLen int) string {
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	return string(r[:maxLen]) + "…"
}

func decodeUIHelperRef(part string) ([]byte, int, int) {
	lines := strings.Split(strings.TrimSpace(part), "\n")
	if len(lines) < 2 {
		return nil, 0, 0
	}
	raw, err := base64.StdEncoding.DecodeString(stripWS(strings.Join(lines[1:], "")))
	if err != nil {
		return nil, 0, 0
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, 0, 0
	}
	return raw, cfg.Width, cfg.Height
}

func decodeUIPNGRef(part string) ([]byte, int, int) {
	raw, err := base64.StdEncoding.DecodeString(stripWS(part))
	if err != nil {
		return nil, 0, 0
	}
	src, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, 0, 0
	}
	scaled := imgutil.ShrinkRGBA(toRGBA(src), 1080)
	var jbuf bytes.Buffer
	if err := jpeg.Encode(&jbuf, scaled, &jpeg.Options{Quality: cleanCacheQual}); err != nil {
		return nil, 0, 0
	}
	return jbuf.Bytes(), scaled.Rect.Dx(), scaled.Rect.Dy()
}
