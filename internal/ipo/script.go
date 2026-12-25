package ipo

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/kumoSleeping/iridium/icu"
)

type cmdKind int

const (
	cmdShot cmdKind = iota + 1
	cmdZoom
	cmdUI
)

type zoomKind int

const (
	zoomZone zoomKind = iota + 1
	zoomLabel
	zoomRect
)

type command struct {
	kind     cmdKind
	zoomKind zoomKind
	zone     icu.ZoneSpec
	label    string
	rx, ry   int
	rw, rh   int
	size     int
}

// ParseScript validates the entire script before locking the phone or running any adb command.
// Any unsupported command rejects the whole script with a message stating "现在只能看".
func ParseScript(script string) ([]command, error) {
	lines := strings.Split(strings.ReplaceAll(script, "\r\n", "\n"), "\n")
	var cmds []command
	for idx, raw := range lines {
		lineNo := idx + 1
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		name := strings.ToLower(fields[0])
		args := fields[1:]
		switch name {
		case "shot":
			if len(args) > 0 {
				return nil, fmt.Errorf("第 %d 行：shot 不接受多余参数（%s）", lineNo, strings.Join(args, " "))
			}
			cmds = append(cmds, command{kind: cmdShot})
		case "ui":
			if len(args) > 0 {
				return nil, fmt.Errorf("第 %d 行：ui 不接受多余参数（%s）", lineNo, strings.Join(args, " "))
			}
			cmds = append(cmds, command{kind: cmdUI})
		case "zoom":
			c, err := parseZoom(lineNo, args)
			if err != nil {
				return nil, err
			}
			cmds = append(cmds, c)
		default:
			return nil, fmt.Errorf("第 %d 行：ipo 现在只能看屏幕（仅支持 shot、zoom、ui），不支持 %s", lineNo, name)
		}
	}
	if len(cmds) == 0 {
		return nil, fmt.Errorf("脚本为空（现在只能看，支持 shot、zoom、ui）")
	}
	return cmds, nil
}

func parseZoom(lineNo int, args []string) (command, error) {
	c := command{kind: cmdZoom, size: 640}
	var target string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--size" {
			if i+1 >= len(args) {
				return c, fmt.Errorf("第 %d 行：zoom --size 缺少像素值", lineNo)
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n <= 0 {
				return c, fmt.Errorf("第 %d 行：zoom --size 必须是正整数（收到 %q）", lineNo, args[i])
			}
			c.size = n
			continue
		}
		if strings.HasPrefix(a, "--size=") {
			val := strings.TrimPrefix(a, "--size=")
			n, err := strconv.Atoi(val)
			if err != nil || n <= 0 {
				return c, fmt.Errorf("第 %d 行：zoom --size 必须是正整数（收到 %q）", lineNo, val)
			}
			c.size = n
			continue
		}
		if target != "" {
			return c, fmt.Errorf("第 %d 行：zoom 参数过多（%q）", lineNo, a)
		}
		target = a
	}
	if target == "" {
		return c, fmt.Errorf("第 %d 行：zoom 缺少目标（A..F、色标如 C4/U3 或 x,y,w,h）", lineNo)
	}
	if z, ok := icu.ParseZoneName(target); ok {
		c.zoomKind = zoomZone
		c.zone = z
		return c, nil
	}
	if strings.Contains(target, ",") {
		parts := strings.Split(target, ",")
		if len(parts) != 4 {
			return c, fmt.Errorf("第 %d 行：zoom 区域格式应为 x,y,w,h（收到 %q）", lineNo, target)
		}
		var vals [4]int
		for i, p := range parts {
			n, err := strconv.Atoi(strings.TrimSpace(p))
			if err != nil {
				return c, fmt.Errorf("第 %d 行：zoom 区域坐标必须是整数（收到 %q）", lineNo, target)
			}
			vals[i] = n
		}
		if vals[2] <= 0 || vals[3] <= 0 {
			return c, fmt.Errorf("第 %d 行：zoom 区域宽高必须大于 0（收到 %q）", lineNo, target)
		}
		c.zoomKind = zoomRect
		c.rx, c.ry, c.rw, c.rh = vals[0], vals[1], vals[2], vals[3]
		return c, nil
	}
	upper := strings.ToUpper(target)
	if isLabel(upper) {
		c.zoomKind = zoomLabel
		c.label = upper
		return c, nil
	}
	return c, fmt.Errorf("第 %d 行：无法识别 zoom 目标 %q（支持 A..F、色标如 C4/U3 或 x,y,w,h）", lineNo, target)
}

func isLabel(s string) bool {
	if len(s) < 2 {
		return false
	}
	prefix := s[0]
	if prefix != 'U' && (prefix < 'A' || prefix > 'F') {
		return false
	}
	n, err := strconv.Atoi(s[1:])
	return err == nil && n > 0
}
