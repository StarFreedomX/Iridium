package ipo

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/kumoSleeping/iridium/icu"
)

type cmdKind int

const (
	cmdShot cmdKind = iota + 1
	cmdZoom
	cmdUI
	cmdTap
	cmdHold
	cmdSwipe
	cmdScroll
	cmdType
	cmdBack
	cmdHome
	cmdRecents
	cmdKey
	cmdWake
	cmdApps
	cmdOpen
)

type zoomKind int

const (
	zoomZone zoomKind = iota + 1
	zoomLabel
	zoomRect
)

type targetRef struct {
	kind  zoomKind
	label string
	x, y  int
}

type command struct {
	kind           cmdKind
	lineNo         int
	raw            string
	zoomKind       zoomKind
	zone           icu.ZoneSpec
	label          string
	rx, ry, rw, rh int
	size           int
	target, to     targetRef
	double, paste  bool
	ms, amount     int
	text           string
	keyName        string
	keyCode        int
	pkg            string
}

var (
	zoneLabelRe = regexp.MustCompile(`^[A-Fa-f][1-9][0-9]?$`)
	uiLabelRe   = regexp.MustCompile(`^[Uu][1-9][0-9]{0,2}$`)
	pkgNameRe   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+$`)
	appsFiltRe  = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	allowedKeys = map[string]int{
		"enter": 66, "tab": 61, "space": 62, "backspace": 67, "del": 67, "forward_del": 112, "delete": 112,
		"escape": 111, "esc": 111, "up": 19, "down": 20, "left": 21, "right": 22,
		"page_up": 92, "pageup": 92, "page_down": 93, "pagedown": 93, "move_home": 122, "move_end": 123,
		"back": 4, "home": 3, "recents": 187, "search": 84, "volume_up": 24, "volume_down": 25, "volume_mute": 164,
	}
	noArgCmds = map[string]cmdKind{"shot": cmdShot, "ui": cmdUI, "back": cmdBack, "home": cmdHome, "recents": cmdRecents, "wake": cmdWake}
)

// ParseScript validates every line before locking the phone or running any adb command.
func ParseScript(script string) ([]command, error) {
	var cmds []command
	for idx, raw := range strings.Split(strings.ReplaceAll(script, "\r\n", "\n"), "\n") {
		lineNo, line := idx+1, strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		name, args, rest := strings.ToLower(fields[0]), fields[1:], strings.TrimSpace(line[len(fields[0]):])
		c := command{lineNo: lineNo, raw: line}
		var err error
		if k, ok := noArgCmds[name]; ok {
			if len(args) > 0 {
				return nil, fmt.Errorf("第 %d 行：%s 不接受多余参数（%s）", lineNo, name, strings.Join(args, " "))
			}
			c.kind = k
		} else {
			switch name {
			case "zoom":
				c, err = parseZoom(c, args)
			case "tap":
				c, err = parseTargetCmd(c, cmdTap, args, 1, "--double", 0, 0, 0)
			case "hold":
				c, err = parseTargetCmd(c, cmdHold, args, 1, "--ms", 600, 300, 5000)
			case "swipe":
				c, err = parseTargetCmd(c, cmdSwipe, args, 2, "--ms", 300, 100, 3000)
			case "scroll":
				if len(args) != 2 {
					return nil, fmt.Errorf("第 %d 行：scroll 需要目标和格数（负数向下看更多，如 scroll C4 -5）", lineNo)
				}
				c.kind = cmdScroll
				if c.target, err = parseTargetRef(lineNo, args[0]); err != nil {
					return nil, err
				}
				n, e := strconv.Atoi(args[1])
				if e != nil || n == 0 || n < -20 || n > 20 {
					return nil, fmt.Errorf("第 %d 行：scroll 格数须为 -20..20 的非零整数（收到 %q）", lineNo, args[1])
				}
				c.amount = n
			case "type":
				c, err = parseType(c, rest)
			case "key":
				if len(args) != 1 {
					return nil, fmt.Errorf("第 %d 行：key 需要 1 个按键名", lineNo)
				}
				k := strings.ToLower(args[0])
				code, ok := allowedKeys[k]
				if !ok {
					return nil, fmt.Errorf("第 %d 行：key 不支持 %q（禁止电源键与任意数字键码）", lineNo, args[0])
				}
				c.kind, c.keyName, c.keyCode = cmdKey, k, code
			case "apps":
				if len(args) > 1 || (len(args) == 1 && !appsFiltRe.MatchString(args[0])) {
					return nil, fmt.Errorf("第 %d 行：apps 最多接受 1 个字母/数字/._- 过滤词", lineNo)
				}
				if c.kind = cmdApps; len(args) == 1 {
					c.text = args[0]
				}
			case "open":
				if len(args) != 1 || !pkgNameRe.MatchString(args[0]) {
					return nil, fmt.Errorf("第 %d 行：open 需要合法安卓包名（如 com.android.settings）", lineNo)
				}
				c.kind, c.pkg = cmdOpen, args[0]
			case "click", "double_click", "dblclick":
				return nil, fmt.Errorf("第 %d 行：请改用 tap <目标>（双击加 --double，长按用 hold <目标>）", lineNo)
			case "drag", "down", "move", "up":
				return nil, fmt.Errorf("第 %d 行：请改用 swipe <从> <到> 或 scroll <目标> <格数>", lineNo)
			case "right_click", "hover", "pinch":
				return nil, fmt.Errorf("第 %d 行：手机不支持 %s", lineNo, name)
			case "wait", "sleep":
				return nil, fmt.Errorf("第 %d 行：ipo 不支持手动等待，每次操作后会自动等待画面稳定", lineNo)
			case "unlock":
				return nil, fmt.Errorf("第 %d 行：ipo 不自动解锁，有锁屏密码时请人在手机上解锁", lineNo)
			case "record":
				return nil, fmt.Errorf("第 %d 行：ipo 暂不支持录像", lineNo)
			default:
				return nil, fmt.Errorf("第 %d 行：不支持的命令 %q", lineNo, name)
			}
		}
		if err != nil {
			return nil, err
		}
		cmds = append(cmds, c)
	}
	if len(cmds) == 0 {
		return nil, fmt.Errorf("脚本为空")
	}
	return cmds, nil
}

func parseIntFlag(lineNo int, flag string, args []string, i, lo, hi int) (int, int, error) {
	raw, next := "", i
	if strings.HasPrefix(args[i], flag+"=") {
		raw = strings.TrimPrefix(args[i], flag+"=")
	} else if i+1 < len(args) {
		raw, next = args[i+1], i+1
	} else {
		return 0, i, fmt.Errorf("第 %d 行：%s 缺少整数参数", lineNo, flag)
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < lo || n > hi {
		return 0, i, fmt.Errorf("第 %d 行：%s 须为 %d..%d 的整数（收到 %q）", lineNo, flag, lo, hi, raw)
	}
	return n, next, nil
}

func parseTargetCmd(c command, kind cmdKind, args []string, want int, flag string, def, lo, hi int) (command, error) {
	c.kind, c.ms = kind, def
	var toks []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if flag == "--double" && a == "--double" {
			c.double = true
			continue
		}
		if flag == "--ms" && (a == "--ms" || strings.HasPrefix(a, "--ms=")) {
			n, ni, err := parseIntFlag(c.lineNo, "--ms", args, i, lo, hi)
			if err != nil {
				return c, err
			}
			c.ms, i = n, ni
			continue
		}
		toks = append(toks, a)
	}
	if len(toks) != want {
		return c, fmt.Errorf("第 %d 行：需要 %d 个目标参数（收到 %d 个）", c.lineNo, want, len(toks))
	}
	var err error
	if c.target, err = parseTargetRef(c.lineNo, toks[0]); err != nil {
		return c, err
	}
	if want == 2 {
		if c.to, err = parseTargetRef(c.lineNo, toks[1]); err != nil {
			return c, err
		}
	}
	return c, nil
}

func parseTargetRef(lineNo int, tok string) (targetRef, error) {
	t := strings.TrimSpace(tok)
	if parts := strings.Split(t, ","); len(parts) == 2 {
		x, e1 := strconv.Atoi(strings.TrimSpace(parts[0]))
		y, e2 := strconv.Atoi(strings.TrimSpace(parts[1]))
		if e1 != nil || e2 != nil || x < 0 || y < 0 {
			return targetRef{}, fmt.Errorf("第 %d 行：无效像素坐标 %q", lineNo, tok)
		}
		return targetRef{kind: zoomRect, x: x, y: y}, nil
	}
	up := strings.ToUpper(t)
	if zoneLabelRe.MatchString(up) {
		return targetRef{kind: zoomZone, label: up}, nil
	}
	if uiLabelRe.MatchString(up) {
		return targetRef{kind: zoomLabel, label: up}, nil
	}
	return targetRef{}, fmt.Errorf("第 %d 行：无法识别目标 %q（支持色标 C4、控件 U3 或坐标 x,y）", lineNo, tok)
}

func parseType(c command, rest string) (command, error) {
	c.kind = cmdType
	s := strings.TrimSpace(rest)
	if s == "--paste" {
		return c, fmt.Errorf("第 %d 行：type 缺少文字", c.lineNo)
	}
	if strings.HasPrefix(s, "--paste ") || strings.HasPrefix(s, "--paste\t") {
		c.paste = true
		s = strings.TrimSpace(s[len("--paste"):])
	}
	if s == "" {
		return c, fmt.Errorf("第 %d 行：type 缺少文字", c.lineNo)
	}
	val := s
	switch s[0] {
	case '"':
		var b strings.Builder
		closed := false
		for i := 1; i < len(s); i++ {
			ch := s[i]
			if ch == '\\' && i+1 < len(s) && (s[i+1] == '"' || s[i+1] == '\\') {
				b.WriteByte(s[i+1])
				i++
				continue
			}
			if ch == '"' {
				tail := strings.TrimSpace(s[i+1:])
				if tail == "--paste" {
					c.paste = true
				} else if tail != "" {
					return c, fmt.Errorf("第 %d 行：type 双引号闭合后有多余内容", c.lineNo)
				}
				closed = true
				break
			}
			b.WriteByte(ch)
		}
		if !closed {
			return c, fmt.Errorf("第 %d 行：type 双引号未闭合", c.lineNo)
		}
		val = b.String()
	case '\'':
		end := strings.IndexByte(s[1:], '\'')
		if end < 0 {
			return c, fmt.Errorf("第 %d 行：type 单引号未闭合或后面有多余内容", c.lineNo)
		}
		tail := strings.TrimSpace(s[end+2:])
		if tail == "--paste" {
			c.paste = true
		} else if tail != "" {
			return c, fmt.Errorf("第 %d 行：type 单引号未闭合或后面有多余内容", c.lineNo)
		}
		val = s[1 : end+1]
	default:
		if strings.HasSuffix(s, " --paste") || strings.HasSuffix(s, "\t--paste") {
			c.paste = true
			val = strings.TrimSpace(s[:len(s)-len("--paste")])
		}
	}
	if val == "" {
		return c, fmt.Errorf("第 %d 行：type 内容为空", c.lineNo)
	}
	if !utf8.ValidString(val) {
		return c, fmt.Errorf("第 %d 行：type 包含无效 UTF-8 字符（整段脚本未执行）", c.lineNo)
	}
	for _, r := range val {
		if r < 0x20 || r == 0x7F || unicode.IsControl(r) {
			return c, fmt.Errorf("第 %d 行：type 不支持换行或控制字符，请改用 key enter / key tab（整段脚本未执行）", c.lineNo)
		}
	}
	c.text = val
	return c, nil
}

func isASCIIPrintable(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7E {
			return false
		}
	}
	return true
}

func parseZoom(c command, args []string) (command, error) {
	c.kind, c.size = cmdZoom, 640
	target := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--size" || strings.HasPrefix(a, "--size=") {
			n, ni, err := parseIntFlag(c.lineNo, "--size", args, i, 1, 4096)
			if err != nil {
				return c, err
			}
			c.size, i = n, ni
			continue
		}
		if target != "" {
			return c, fmt.Errorf("第 %d 行：zoom 参数过多（%q）", c.lineNo, a)
		}
		target = a
	}
	if target == "" {
		return c, fmt.Errorf("第 %d 行：zoom 缺少目标（支持区域 A..F、色标 C4/U3 或坐标 x,y,w,h）", c.lineNo)
	}
	if z, ok := icu.ParseZoneName(target); ok {
		c.zoomKind, c.zone = zoomZone, z
		return c, nil
	}
	if parts := strings.Split(target, ","); len(parts) == 4 {
		var v [4]int
		for i, p := range parts {
			n, err := strconv.Atoi(strings.TrimSpace(p))
			if err != nil {
				return c, fmt.Errorf("第 %d 行：zoom 区域坐标必须是整数（%q）", c.lineNo, target)
			}
			v[i] = n
		}
		if v[2] <= 0 || v[3] <= 0 {
			return c, fmt.Errorf("第 %d 行：zoom 区域宽高必须大于 0（%q）", c.lineNo, target)
		}
		c.zoomKind, c.rx, c.ry, c.rw, c.rh = zoomRect, v[0], v[1], v[2], v[3]
		return c, nil
	}
	up := strings.ToUpper(target)
	if zoneLabelRe.MatchString(up) || uiLabelRe.MatchString(up) {
		c.zoomKind, c.label = zoomLabel, up
		return c, nil
	}
	return c, fmt.Errorf("第 %d 行：无法识别的 zoom 目标 %q", c.lineNo, target)
}
