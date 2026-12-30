package ipo

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kumoSleeping/iridium/icu"
	"github.com/kumoSleeping/iridium/icu/uimark"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/ipo/imgutil"
)

const (
	maxSessionCaches    = 16
	sessionCacheTTL     = 15 * time.Minute
	cleanCacheQual      = 88
	helperRetryCooldown = 60 * time.Second
)

type cacheKey struct {
	session [sha256.Size]byte
	phoneID string
}

type sessionState struct {
	// Returned full-screen image baseline (for color marks C4, pixel coords x,y, zoom).
	cleanJPEG    []byte
	outW, outH   int
	origW, origH int
	frontPkg     string
	focusWin     string
	marks        map[string]image.Rectangle
	// UI control tree baseline (for U1..Un labels, independent of cleanJPEG).
	ui, uiOrig       map[string]image.Rectangle
	uiOrigW, uiOrigH int
	uiJPEG           []byte
	uiOutW, uiOutH   int
	uiPkg, uiWin     string
	// Live active screen metadata (for targetless type / non-nav key, even under --no-image).
	curPkg, curWin     string
	curOrigW, curOrigH int
	lastUsed           time.Time
}

func clearUIState(st *sessionState) {
	st.ui, st.uiOrig, st.uiOrigW, st.uiOrigH = nil, nil, 0, 0
	st.uiJPEG, st.uiOutW, st.uiOutH = nil, 0, 0
	st.uiPkg, st.uiWin = "", ""
}

func copyUIState(dst, src *sessionState) {
	dst.ui, dst.uiOrig = maps.Clone(src.ui), maps.Clone(src.uiOrig)
	dst.uiOrigW, dst.uiOrigH = src.uiOrigW, src.uiOrigH
	dst.uiJPEG, dst.uiOutW, dst.uiOutH = src.uiJPEG, src.uiOutW, src.uiOutH
	dst.uiPkg, dst.uiWin = src.uiPkg, src.uiWin
}

func cloneSessionState(st *sessionState) *sessionState {
	if st == nil {
		return &sessionState{}
	}
	cp := *st
	cp.marks, cp.ui, cp.uiOrig = maps.Clone(st.marks), maps.Clone(st.ui), maps.Clone(st.uiOrig)
	return &cp
}

type phoneState struct {
	sem                      chan struct{}
	abi, fallback            string
	disabled                 bool
	videoUnavailable         bool
	retryAfter               time.Time
	humanSeq                 uint64
	scriptCancel, liveCancel context.CancelFunc
}

func (ps *phoneState) lock(ctx context.Context) error {
	select {
	case ps.sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (ps *phoneState) unlock() { <-ps.sem }

// Engine manages cancelable per-phone locking, bounded compressed session frame caches,
// helper lifecycle, viewing and control commands, plus 1fps live frames.
type Engine struct {
	mu             sync.Mutex
	phones         map[string]*phoneState
	sessions       map[cacheKey]*sessionState
	helperOverride map[string]helperMetaCache
}

func NewEngine() *Engine {
	return &Engine{phones: map[string]*phoneState{}, sessions: map[cacheKey]*sessionState{}}
}

// SetHelperForTest injects a gzipped helper binary on this Engine instance for tests.
func (e *Engine) SetHelperForTest(arch string, gz []byte) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.helperOverride == nil {
		e.helperOverride = map[string]helperMetaCache{}
	}
	if len(gz) == 0 {
		delete(e.helperOverride, arch)
		return
	}
	full, h16, ok := digestHelperGZ(gz)
	e.helperOverride[arch] = helperMetaCache{gz: gz, fullHash: full, hash16: h16, ok: ok}
}

func (e *Engine) embeddedHelper(arch string) ([]byte, string, string, bool) {
	e.mu.Lock()
	if ov, ok := e.helperOverride[arch]; ok {
		e.mu.Unlock()
		return ov.gz, ov.fullHash, ov.hash16, ov.ok
	}
	e.mu.Unlock()
	return EmbeddedHelper(arch)
}

func (e *Engine) phoneLocked(id string) *phoneState {
	ps, ok := e.phones[id]
	if !ok {
		ps = &phoneState{sem: make(chan struct{}, 1)}
		e.phones[id] = ps
	}
	return ps
}
func (e *Engine) phone(id string) *phoneState {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.phoneLocked(id)
}

func (e *Engine) DropPhone(id string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if ps := e.phones[id]; ps != nil {
		if ps.scriptCancel != nil {
			ps.scriptCancel()
		}
		if ps.liveCancel != nil {
			ps.liveCancel()
		}
	}
	delete(e.phones, id)
	for k := range e.sessions {
		if k.phoneID == id {
			delete(e.sessions, k)
		}
	}
}

// FallbackReason returns the language-neutral helper fallback code for phoneID, or "".
func (e *Engine) FallbackReason(id string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if ps := e.phones[id]; ps != nil {
		return ps.fallback
	}
	return ""
}

func (e *Engine) shouldSkipHelper(id string, now time.Time) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	ps := e.phones[id]
	return ps != nil && (ps.disabled || (!ps.retryAfter.IsZero() && now.Before(ps.retryAfter)))
}

func (e *Engine) cachedABI(id string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if ps := e.phones[id]; ps != nil {
		return ps.abi
	}
	return ""
}

func (e *Engine) setCachedABI(id, arch string) {
	e.mu.Lock()
	e.phoneLocked(id).abi = arch
	e.mu.Unlock()
}

func (e *Engine) setFallback(id, code string, permanent bool) {
	e.mu.Lock()
	ps := e.phoneLocked(id)
	ps.fallback = code
	if permanent {
		ps.disabled, ps.retryAfter = true, time.Time{}
	} else if !ps.disabled {
		ps.retryAfter = time.Now().Add(helperRetryCooldown)
	}
	e.mu.Unlock()
}

func (e *Engine) clearFallback(id string) {
	e.mu.Lock()
	if ps := e.phones[id]; ps != nil {
		ps.fallback, ps.disabled, ps.retryAfter = "", false, time.Time{}
	}
	e.mu.Unlock()
}

func sameOrientation(w1, h1, w2, h2 int) bool {
	if w1 <= 0 || h1 <= 0 || w2 <= 0 || h2 <= 0 {
		return true
	}
	return (w1 > h1) == (w2 > h2) && (w1 < h1) == (w2 < h2)
}

func (e *Engine) pruneSessionsLocked(now time.Time) {
	for k, st := range e.sessions {
		if now.Sub(st.lastUsed) > sessionCacheTTL {
			delete(e.sessions, k)
		}
	}
	for len(e.sessions) > maxSessionCaches {
		var oldestKey cacheKey
		var oldestAt time.Time
		first := true
		for k, st := range e.sessions {
			if first || st.lastUsed.Before(oldestAt) {
				oldestKey, oldestAt, first = k, st.lastUsed, false
			}
		}
		if first {
			break
		}
		delete(e.sessions, oldestKey)
	}
}

func (e *Engine) clearSessionCache(key cacheKey) {
	e.mu.Lock()
	delete(e.sessions, key)
	e.mu.Unlock()
}

func lockNotice(meta screenMeta) string {
	if !meta.Locked {
		return ""
	}
	if meta.LockSec {
		return " state=locked (手机处于有密码锁屏界面，不会自动解锁，请先在手机上解锁)"
	}
	return " state=locked (手机处于锁屏界面，可 swipe 滑开)"
}

func buildCaptureSnap(base *sessionState, now time.Time, res *captureResult, preserveUI, overwriteMeta, noZones bool) (*sessionState, *image.RGBA, bool, string, error) {
	var jbuf bytes.Buffer
	if err := jpeg.Encode(&jbuf, res.Img, &jpeg.Options{Quality: cleanCacheQual}); err != nil {
		return nil, nil, false, "", fmt.Errorf("编码缓存图片失败: %w", err)
	}
	zoned := icu.AssignZones(res.Img.Bounds(), res.Marks, 0, "")
	marksMap := make(map[string]image.Rectangle, len(zoned))
	for _, m := range zoned {
		marksMap[m.Label] = m.Rect
	}
	snap := cloneSessionState(base)
	hadBase := base != nil && len(base.cleanJPEG) > 0
	snap.cleanJPEG, snap.outW, snap.outH, snap.origW, snap.origH, snap.marks, snap.lastUsed = jbuf.Bytes(), res.OutW, res.OutH, res.OrigW, res.OrigH, marksMap, now
	// Unconditionally overwrite focusWin/frontPkg when full screen metadata was fetched so a
	// fresh shade/dialog/app with an empty window clears the previous stale window id.
	if overwriteMeta {
		snap.frontPkg, snap.focusWin = res.Meta.FrontPkg, res.Meta.FocusWin
		snap.curPkg, snap.curWin = res.Meta.FrontPkg, res.Meta.FocusWin
	} else {
		if res.Meta.FrontPkg != "" {
			snap.frontPkg, snap.curPkg = res.Meta.FrontPkg, res.Meta.FrontPkg
		}
		if res.Meta.FocusWin != "" {
			snap.focusWin, snap.curWin = res.Meta.FocusWin, res.Meta.FocusWin
		}
	}
	snap.curOrigW, snap.curOrigH = res.OrigW, res.OrigH
	if (!hadBase || preserveUI) && len(snap.uiOrig) > 0 && sameOrientation(snap.uiOrigW, snap.uiOrigH, res.OrigW, res.OrigH) {
		uw, uh := snap.uiOrigW, snap.uiOrigH
		if uw <= 0 || uh <= 0 {
			uw, uh = res.OrigW, res.OrigH
		}
		rebuilt := make([]uiNode, 0, len(snap.uiOrig))
		for lbl, rr := range snap.uiOrig {
			rebuilt = append(rebuilt, uiNode{Label: lbl, Rect: rr})
		}
		_, snap.ui = scaleUINodes(rebuilt, uw, uh, res.OutW, res.OutH)
	} else {
		clearUIState(snap)
	}
	img, raw := res.Img, true
	if !noZones {
		img, raw = icu.OverlayZoned(res.Img, zoned, ""), false
	}
	meta := fmt.Sprintf("shot %dx%d (orig %dx%d) captures=%d marks=%d", res.OutW, res.OutH, res.OrigW, res.OrigH, res.Captures, len(zoned))
	if !res.Settled {
		meta += " state=still_moving (画面仍在变化，已返回最新一帧)"
	}
	meta += lockNotice(res.Meta)
	if res.UsedFB {
		meta += " backend=screencap"
	}
	return snap, img, raw, meta, nil
}

func (e *Engine) commitSessionSnap(key cacheKey, now time.Time, snap *sessionState) {
	e.mu.Lock()
	snap.lastUsed = now
	e.sessions[key] = snap
	e.pruneSessionsLocked(now)
	e.mu.Unlock()
}

func clampCoord(v, maxDim int) int { return min(max(0, v), max(0, maxDim-1)) }

func resolvePoint(st *sessionState, ref targetRef) (origX, origY, outX, outY int, uiBox image.Rectangle, err error) {
	if st == nil || st.origW <= 0 || st.origH <= 0 || len(st.cleanJPEG) == 0 {
		return 0, 0, 0, 0, image.Rectangle{}, fmt.Errorf("请先执行 shot 获取画面后再使用色标或坐标")
	}
	origW, origH := st.origW, st.origH
	outW, outH := st.outW, st.outH
	if outW <= 0 || outH <= 0 {
		outW, outH = origW, origH
	}
	fromOut := func(x, y int, box image.Rectangle) (int, int, int, int, image.Rectangle, error) {
		return clampCoord(x*origW/outW, origW), clampCoord(y*origH/outH, origH), x, y, box, nil
	}
	switch ref.kind {
	case zoomZone:
		r, ok := st.marks[ref.label]
		if !ok {
			return 0, 0, 0, 0, image.Rectangle{}, fmt.Errorf("找不到色标 %s（请先执行 shot 或 zoom）", ref.label)
		}
		return fromOut((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2, r)
	case zoomLabel:
		if r, ok := st.uiOrig[ref.label]; ok && sameOrientation(st.uiOrigW, st.uiOrigH, origW, origH) {
			ox, oy := clampCoord((r.Min.X+r.Max.X)/2, origW), clampCoord((r.Min.Y+r.Max.Y)/2, origH)
			sb := image.Rect(r.Min.X*outW/origW, r.Min.Y*outH/origH, r.Max.X*outW/origW, r.Max.Y*outH/origH)
			return ox, oy, clampCoord(ox*outW/origW, outW), clampCoord(oy*outH/origH, outH), sb, nil
		}
		if r, ok := st.ui[ref.label]; ok {
			return fromOut((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2, r)
		}
		return 0, 0, 0, 0, image.Rectangle{}, fmt.Errorf("找不到控件编号 %s（请先执行 ui）", ref.label)
	case zoomRect:
		if ref.x < 0 || ref.y < 0 || ref.x >= outW || ref.y >= outH {
			return 0, 0, 0, 0, image.Rectangle{}, fmt.Errorf("坐标 (%d,%d) 超出上次画面范围 (%dx%d)", ref.x, ref.y, outW, outH)
		}
		return fromOut(ref.x, ref.y, image.Rectangle{})
	}
	return 0, 0, 0, 0, image.Rectangle{}, fmt.Errorf("无效的目标")
}

func resolveUIPoint(st *sessionState, label string) (origX, origY, outX, outY int, uiBox image.Rectangle, err error) {
	if st == nil || st.uiOrigW <= 0 || st.uiOrigH <= 0 {
		return 0, 0, 0, 0, image.Rectangle{}, fmt.Errorf("找不到控件编号 %s（请先执行 ui）", label)
	}
	r, ok := st.uiOrig[label]
	if !ok {
		return 0, 0, 0, 0, image.Rectangle{}, fmt.Errorf("找不到控件编号 %s（请先执行 ui）", label)
	}
	ox, oy := clampCoord((r.Min.X+r.Max.X)/2, st.uiOrigW), clampCoord((r.Min.Y+r.Max.Y)/2, st.uiOrigH)
	outW, outH := st.uiOutW, st.uiOutH
	if outW <= 0 || outH <= 0 {
		outW, outH = st.uiOrigW, st.uiOrigH
	}
	sb := image.Rect(r.Min.X*outW/st.uiOrigW, r.Min.Y*outH/st.uiOrigH, r.Max.X*outW/st.uiOrigW, r.Max.Y*outH/st.uiOrigH)
	return ox, oy, clampCoord(ox*outW/st.uiOrigW, outW), clampCoord(oy*outH/st.uiOrigH, outH), sb, nil
}

func (e *Engine) buildActionSpec(shown, latest *sessionState, c command, force bool) (actionSpec, *image.RGBA, error) {
	sp := actionSpec{cmd: c, delayMs: 1200, force: force}
	// U labels check the independent UI snapshot from when ui ran; color marks / pixel coords
	// check the last actually-returned full-screen image; type / non-nav key check cur* metadata.
	useUI := (c.kind == cmdTap || c.kind == cmdHold || c.kind == cmdSwipe || c.kind == cmdScroll) && c.target.kind == zoomLabel
	checkSt := shown
	if c.kind == cmdType || c.kind == cmdKey {
		if latest != nil && (latest.curOrigW > 0 || latest.curPkg != "" || latest.curWin != "" || latest.origW > 0 || latest.frontPkg != "" || latest.focusWin != "") {
			checkSt = latest
		}
	}
	var stCopy sessionState
	hasSt := checkSt != nil && (len(checkSt.cleanJPEG) > 0 || checkSt.origW > 0 || checkSt.uiOrigW > 0 || checkSt.frontPkg != "" || checkSt.focusWin != "" || checkSt.curOrigW > 0 || checkSt.curPkg != "" || checkSt.curWin != "")
	if hasSt {
		stCopy = *checkSt
	}

	var decoded *image.RGBA
	var x1, y1, x2, y2 int
	var patchPt image.Point
	var patchBox image.Rectangle
	var patchJPEG []byte
	var expectPkg, expectWin string
	var expectW, expectH int
	needPatch := false

	switch c.kind {
	case cmdTap, cmdHold, cmdSwipe, cmdScroll:
		if !hasSt {
			return sp, nil, fmt.Errorf("请先执行 shot 或 ui 获取画面后再执行 %s", c.raw)
		}
		var ox, oy, ux, uy int
		var uiBox image.Rectangle
		var err error
		if useUI {
			ox, oy, ux, uy, uiBox, err = resolveUIPoint(&stCopy, c.target.label)
			expectPkg, expectWin, expectW, expectH = stCopy.uiPkg, stCopy.uiWin, stCopy.uiOrigW, stCopy.uiOrigH
			patchJPEG = stCopy.uiJPEG
		} else {
			ox, oy, ux, uy, uiBox, err = resolvePoint(&stCopy, c.target)
			expectPkg, expectWin, expectW, expectH = stCopy.frontPkg, stCopy.focusWin, stCopy.origW, stCopy.origH
			patchJPEG = stCopy.cleanJPEG
		}
		if err != nil {
			return sp, nil, err
		}
		// scroll intentionally skips local pixel-patch checks so consecutive scrolls succeed.
		x1, y1, patchPt, patchBox = ox, oy, image.Pt(ux, uy), uiBox
		needPatch = c.kind == cmdTap || c.kind == cmdHold || c.kind == cmdSwipe
		sp.hasPt, sp.actOrigX, sp.actOrigY, sp.checkScreen = true, ox, oy, true
		switch c.kind {
		case cmdTap:
			sp.actOp = "click"
			if c.double {
				sp.actOp = "double_click"
			}
		case cmdHold:
			sp.actOp = "hold"
		case cmdSwipe:
			sp.actOp = "swipe"
			var ox2, oy2 int
			if c.to.kind == zoomLabel {
				ox2, oy2, _, _, _, err = resolveUIPoint(&stCopy, c.to.label)
			} else {
				ox2, oy2, _, _, _, err = resolvePoint(&stCopy, c.to)
			}
			if err != nil {
				return sp, nil, err
			}
			x2, y2 = ox2, oy2
		case cmdScroll:
			sp.actOp = "scroll"
			oh := expectH
			if oh <= 0 {
				oh = stCopy.origH
			}
			if oh <= 0 {
				oh = stCopy.uiOrigH
			}
			n := c.amount
			if n < 0 {
				n = -n
			}
			dist := max(min(oh/3, 120), min(oh*65/100, n*oh/10))
			minY, maxY := oh*12/100, oh*88/100
			if c.amount < 0 {
				// negative scrolls down to see more content -> finger drags UP
				y1 = min(maxY, max(minY+dist, oy+dist/2))
				y2 = max(minY, y1-dist)
			} else {
				y1 = max(minY, min(maxY-dist, oy-dist/2))
				y2 = min(maxY, y1+dist)
			}
			x2, c.ms = x1, min(800, 220+n*30)
			sp.cmd.ms = c.ms
		}
	case cmdType:
		sp.checkScreen = hasSt
		if stCopy.curOrigW > 0 || stCopy.curPkg != "" || stCopy.curWin != "" {
			expectPkg, expectWin, expectW, expectH = stCopy.curPkg, stCopy.curWin, stCopy.curOrigW, stCopy.curOrigH
		} else {
			expectPkg, expectWin, expectW, expectH = stCopy.frontPkg, stCopy.focusWin, stCopy.origW, stCopy.origH
			if expectW <= 0 || expectH <= 0 {
				expectPkg, expectWin, expectW, expectH = stCopy.uiPkg, stCopy.uiWin, stCopy.uiOrigW, stCopy.uiOrigH
			}
		}
	case cmdBack, cmdHome, cmdRecents:
		sp.allowSecure = true
	case cmdKey:
		if c.keyName == "back" || c.keyName == "home" || c.keyName == "recents" {
			sp.allowSecure = true
		} else {
			sp.checkScreen = hasSt
			if stCopy.curOrigW > 0 || stCopy.curPkg != "" || stCopy.curWin != "" {
				expectPkg, expectWin, expectW, expectH = stCopy.curPkg, stCopy.curWin, stCopy.curOrigW, stCopy.curOrigH
			} else {
				expectPkg, expectWin, expectW, expectH = stCopy.frontPkg, stCopy.focusWin, stCopy.origW, stCopy.origH
				if expectW <= 0 || expectH <= 0 {
					expectPkg, expectWin, expectW, expectH = stCopy.uiPkg, stCopy.uiWin, stCopy.uiOrigW, stCopy.uiOrigH
				}
			}
		}
	case cmdWake:
		sp.allowOff, sp.allowLockS, sp.delayMs = true, true, 600
	case cmdOpen:
		sp.isOpen = true
	}

	if sp.checkScreen && hasSt {
		sp.expectPkg, sp.expectWin, sp.expectW, sp.expectH = expectPkg, expectWin, expectW, expectH
		if needPatch && !force && len(patchJPEG) > 0 {
			if src, err := jpeg.Decode(bytes.NewReader(patchJPEG)); err == nil {
				decoded = toRGBA(src)
				pr := imgutil.TargetPatchRect(decoded.Bounds(), patchPt)
				if !patchBox.Empty() {
					pr = imgutil.TargetPatchRectForBox(decoded.Bounds(), patchBox)
				}
				if grid, ok := imgutil.TargetPatchAt(decoded, pr); ok {
					sp.patchRect, sp.patchHex = pr, hex.EncodeToString(grid[:])
				}
			}
		}
	}
	sp.actionShell = buildActionShell(c, x1, y1, x2, y2)
	return sp, decoded, nil
}

type actionOverlay struct {
	op           string
	origX, origY int
	preW, preH   int
}

type actStatus uint8

const (
	actNotRun actStatus = iota
	actDone
	actUncertain
)

type actOut struct {
	status     actStatus
	snap       *sessionState
	img        *image.RGBA
	raw        bool
	w, h       int
	line       string
	touchAfter bool
	ov         *actionOverlay
	err        error
}

func preReasonText(code string, c command) string {
	switch code {
	case "screen_off":
		return fmt.Sprintf("第 %d 行（%s）未执行：手机屏幕已关闭，请先执行 wake 点亮屏幕", c.lineNo, c.raw)
	case "secure":
		return fmt.Sprintf("第 %d 行（%s）未执行：当前页面禁止截图与触控/输入操作（FLAG_SECURE），可使用 back、home 或 recents 离开当前页面", c.lineNo, c.raw)
	case "locksec":
		return fmt.Sprintf("第 %d 行（%s）未执行：手机处于有密码的锁屏界面，ipo 不会自动解锁，请先在手机上解锁", c.lineNo, c.raw)
	case "human_touch":
		return fmt.Sprintf("检测到有人正在触碰手机屏幕，脚本已停在第 %d 行（%s），该行未执行", c.lineNo, c.raw)
	case "no_such_app":
		return fmt.Sprintf("第 %d 行（%s）未执行：手机上未找到该应用包名", c.lineNo, c.raw)
	case "check_failed":
		return fmt.Sprintf("第 %d 行（%s）未执行：防点错检查失败，未确认屏幕状态", c.lineNo, c.raw)
	case "paste_unavailable":
		return fmt.Sprintf("第 %d 行（%s）未执行：该手机限制了后台剪贴板写入，无法自动粘贴中文或非 ASCII 文字", c.lineNo, c.raw)
	}
	return fmt.Sprintf("第 %d 行（%s）未执行：%s", c.lineNo, c.raw, code)
}

func mismatchReasonText(reason string, c command) string {
	switch {
	case strings.HasPrefix(reason, "front_app:"):
		return fmt.Sprintf("第 %d 行（%s）未执行：前台应用已变化（当前为 %s），已返回最新画面", c.lineNo, c.raw, strings.TrimPrefix(reason, "front_app:"))
	case reason == "orient":
		return fmt.Sprintf("第 %d 行（%s）未执行：屏幕方向已变化，已返回最新画面", c.lineNo, c.raw)
	case reason == "window":
		return fmt.Sprintf("第 %d 行（%s）未执行：当前焦点窗口已变化（可能弹出了对话框或菜单），已返回最新画面", c.lineNo, c.raw)
	case reason == "patch":
		return fmt.Sprintf("第 %d 行（%s）未执行：目标区域画面已变化，已返回最新画面", c.lineNo, c.raw)
	}
	return fmt.Sprintf("第 %d 行（%s）未执行：画面已变化（%s），已返回最新画面", c.lineNo, c.raw, reason)
}

func actErrNoPost(c command, touchAfter bool, cause error) actOut {
	detail := ""
	if cause != nil {
		detail = fmt.Sprintf("（%v）", cause)
	}
	return actOut{status: actDone, touchAfter: touchAfter, err: fmt.Errorf("第 %d 行（%s）操作已发出，但未能获取操作后的新画面%s；请先执行 shot 查看当前屏幕，不要直接重复执行", c.lineNo, c.raw, detail)}
}

func actTransportErr(ctx context.Context, t Target, r Runner, c command, out string, runErr error, acted bool) actOut {
	if acted {
		if ctx.Err() != nil && errors.Is(ctx.Err(), context.Canceled) {
			return actErrNoPost(c, false, fmt.Errorf("获取新画面被中断"))
		}
		return actErrNoPost(c, false, classifyADBError(ctx, t, r, out, runErr))
	}
	if ctx.Err() != nil && errors.Is(ctx.Err(), context.Canceled) {
		return actOut{status: actUncertain, err: ctx.Err()}
	}
	clsErr := classifyADBError(ctx, t, r, out, runErr)
	var ae *ADBError
	if !errors.Is(runErr, context.DeadlineExceeded) && errors.As(clsErr, &ae) {
		switch ae.Code {
		case "disconnected", "unauthorized", "no_adb", "computer_offline", "no_shell":
			return actOut{status: actNotRun, err: fmt.Errorf("第 %d 行（%s）未执行：%v", c.lineNo, c.raw, clsErr)}
		}
	}
	kind := "连接中断"
	if errors.Is(runErr, context.DeadlineExceeded) {
		kind = "超时"
	}
	return actOut{status: actUncertain, err: fmt.Errorf("第 %d 行（%s）执行途中%s（%v），无法确认操作是否已生效；请先执行 shot 查看当前屏幕，不要直接重复执行", c.lineNo, c.raw, kind, clsErr)}
}

func finishActionWithRes(base *sessionState, sp actionSpec, res *captureResult, touchAfter, noZones bool) actOut {
	snap, img, raw, meta, err := buildCaptureSnap(base, time.Now(), res, false, true, noZones)
	if snap != nil {
		clearUIState(snap)
	}
	if err != nil {
		return actOut{status: actDone, touchAfter: touchAfter, err: err}
	}
	var ov *actionOverlay
	if sp.hasPt {
		ov = &actionOverlay{op: sp.actOp, origX: sp.actOrigX, origY: sp.actOrigY, preW: sp.expectW, preH: sp.expectH}
	}
	return actOut{status: actDone, snap: snap, img: img, raw: raw, w: res.OutW, h: res.OutH, line: sp.cmd.raw + " -> " + meta, touchAfter: touchAfter, ov: ov}
}

func preBlockWithRes(base *sessionState, capRes *captureResult, overwriteMeta, noZones bool, msg string) actOut {
	if capRes != nil {
		if snap, img, raw, _, err := buildCaptureSnap(base, time.Now(), capRes, false, overwriteMeta, noZones); err == nil {
			clearUIState(snap)
			return actOut{status: actNotRun, snap: snap, img: img, raw: raw, w: capRes.OutW, h: capRes.OutH, err: errors.New(msg)}
		}
	}
	return actOut{status: actNotRun, err: errors.New(msg)}
}

func (e *Engine) runAction(ctx context.Context, t Target, r Runner, base *sessionState, sp actionSpec, preCached *image.RGBA, noZones bool) actOut {
	if err := validateSerial(t.Serial); err != nil {
		return actOut{status: actNotRun, err: fmt.Errorf("第 %d 行（%s）未执行：%w", sp.cmd.lineNo, sp.cmd.raw, err)}
	}
	gz, fullHash, hash16, skip, err := e.ensureHelperInfo(ctx, t, r)
	if err != nil {
		return actOut{status: actNotRun, err: fmt.Errorf("第 %d 行（%s）未执行：%w", sp.cmd.lineNo, sp.cmd.raw, err)}
	}
	if skip {
		return e.runActionFallback(ctx, t, r, base, sp, preCached, noZones)
	}
	execOnce := func() (string, error) {
		actCtx, cancel := withADBTimeout(ctx, actCmdTimeout)
		defer cancel()
		return r.Run(actCtx, t.ADBPath, "-s", t.Serial, "shell", shellCmd(helperActionShell(hash16, fullHash, sp)))
	}
	out, runErr := execOnce()
	if runErr == nil && strings.HasPrefix(strings.TrimSpace(out), "IPO_NEED_HELPER") {
		if dErr := e.deployOrFallback(ctx, t, r, gz, hash16, fullHash); dErr != nil {
			if errors.Is(dErr, context.Canceled) || errors.Is(dErr, context.DeadlineExceeded) {
				return actOut{status: actNotRun, err: fmt.Errorf("第 %d 行（%s）未执行：%w", sp.cmd.lineNo, sp.cmd.raw, dErr)}
			}
			return e.runActionFallback(ctx, t, r, base, sp, preCached, noZones)
		}
		out, runErr = execOnce()
	}
	return e.handleActionOutput(ctx, t, r, base, sp, preCached, out, runErr, noZones, true)
}

func decodePrePayload(payload, frontFallback string) (*captureResult, bool) {
	metaPart, imgPart := "", payload
	hasMeta := false
	if mp, ip, ok := strings.Cut(payload, "IPO_MISMATCH_IMG"); ok {
		metaPart, imgPart, hasMeta = mp, ip, true
	}
	if strings.TrimSpace(imgPart) == "" {
		return nil, false
	}
	cr, err := decodeHelperOutput(imgPart)
	if err != nil {
		return nil, false
	}
	if hasMeta {
		_, pMeta, _ := parseScreenMeta(metaPart)
		cr.Meta = pMeta
	}
	if cr.Meta.FrontPkg == "" && frontFallback != "" {
		cr.Meta.FrontPkg = frontFallback
	}
	return cr, hasMeta
}

func (e *Engine) handleActionOutput(ctx context.Context, t Target, r Runner, base *sessionState, sp actionSpec, preCached *image.RGBA, out string, runErr error, noZones, withHelper bool) actOut {
	norm := strings.ReplaceAll(out, "\r\n", "\n")
	acted := strings.Contains(norm, "\nIPO_ACTED") || strings.HasPrefix(strings.TrimSpace(norm), "IPO_ACTED")
	if runErr != nil {
		return actTransportErr(ctx, t, r, sp.cmd, out, runErr, acted)
	}
	tr := strings.TrimSpace(norm)
	if !acted {
		if strings.HasPrefix(tr, "IPO_PRE:") {
			code, payload, _ := strings.Cut(strings.TrimPrefix(tr, "IPO_PRE:"), "\n")
			code = strings.TrimSpace(code)
			var capRes *captureResult
			overwriteMeta := false
			if code == "locksec" && withHelper {
				capRes, overwriteMeta = decodePrePayload(payload, "")
			}
			return preBlockWithRes(base, capRes, overwriteMeta, noZones, preReasonText(code, sp.cmd))
		}
		if withHelper && strings.HasPrefix(tr, "IPO_PRE_HELPER_DENIED") {
			e.setFallback(t.ID, api.PhoneFallbackExecDenied, true)
			return e.runActionFallback(ctx, t, r, base, sp, preCached, noZones)
		}
		if withHelper && strings.HasPrefix(tr, "IPO_PRE_CHECK_FAIL") {
			e.setFallback(t.ID, api.PhoneFallbackDeployFailed, false)
			return e.runActionFallback(ctx, t, r, base, sp, preCached, noZones)
		}
		if strings.HasPrefix(tr, "IPO_PRE_MISMATCH:") {
			reason, payload, _ := strings.Cut(strings.TrimPrefix(tr, "IPO_PRE_MISMATCH:"), "\n")
			reason = strings.TrimSpace(reason)
			frontFB := ""
			if strings.HasPrefix(reason, "front_app:") {
				frontFB = strings.TrimPrefix(reason, "front_app:")
			}
			capRes, overwriteMeta := decodePrePayload(payload, frontFB)
			return preBlockWithRes(base, capRes, overwriteMeta, noZones, mismatchReasonText(reason, sp.cmd))
		}
		if withHelper && strings.HasPrefix(tr, "IPO_NEED_HELPER") {
			return e.runActionFallback(ctx, t, r, base, sp, preCached, noZones)
		}
		return actOut{status: actNotRun, err: fmt.Errorf("第 %d 行（%s）未执行：未预期的响应", sp.cmd.lineNo, sp.cmd.raw)}
	}

	_, afterAct, _ := strings.Cut(norm, "IPO_ACTED")
	touchAfter := strings.Contains(afterAct, "IPO_TOUCH_AFTER")
	afterTrim := strings.TrimSpace(strings.ReplaceAll(afterAct, "IPO_TOUCH_AFTER", ""))
	if strings.Contains(afterTrim, "IPO_POST_STATE:screen_off") {
		return actOut{status: actDone, line: sp.cmd.raw + " -> done (手机屏幕已关闭)", touchAfter: touchAfter}
	}
	if strings.Contains(afterTrim, "IPO_POST_STATE:secure") {
		return actOut{status: actDone, line: sp.cmd.raw + " -> done (操作已执行；当前停在禁止截图页面 FLAG_SECURE，无新画面返回，可继续用 back 或 home 离开)", touchAfter: touchAfter}
	}
	fallbackPost := func(code string, perm bool) actOut {
		e.setFallback(t.ID, code, perm)
		fbRes, fbErr := e.captureFallback(ctx, t, r, 1080, true, false)
		if fbErr != nil {
			var se *ScreenStateError
			if errors.As(fbErr, &se) {
				msg := se.Message
				if se.State == "secure" {
					msg = "操作已执行；当前停在禁止截图页面 FLAG_SECURE，无新画面返回，可继续用 back 或 home 离开"
				}
				return actOut{status: actDone, line: fmt.Sprintf("%s -> done (%s)", sp.cmd.raw, msg), touchAfter: touchAfter}
			}
			return actErrNoPost(sp.cmd, touchAfter, fbErr)
		}
		return finishActionWithRes(base, sp, fbRes, touchAfter, noZones)
	}
	if !withHelper {
		beforePNG, afterPNG, ok := strings.Cut(afterTrim, "IPO_PNG_START")
		if !ok {
			return actErrNoPost(sp.cmd, touchAfter, nil)
		}
		_, pMeta, _ := parseScreenMeta(beforePNG)
		img, pMeta, decErr := decodePNG(afterPNG, pMeta)
		if decErr != nil {
			return actErrNoPost(sp.cmd, touchAfter, decErr)
		}
		return finishActionWithRes(base, sp, finishFallbackCapture(img, pMeta, 1080, 1, true, false), touchAfter, noZones)
	}
	if strings.Contains(afterTrim, "IPO_POST_HELPER_DENIED") {
		return fallbackPost(api.PhoneFallbackExecDenied, true)
	}
	if strings.Contains(afterTrim, "IPO_POST_HELPER_FAIL:") {
		return fallbackPost(api.PhoneFallbackDeployFailed, false)
	}
	beforeOK, afterOK, ok := strings.Cut(afterTrim, "IPO_POST_OK")
	if !ok {
		return actErrNoPost(sp.cmd, touchAfter, nil)
	}
	_, pMeta, pErr := parseScreenMeta(beforeOK)
	if pErr != nil {
		msg := pErr.Message
		if pErr.State == "secure" {
			msg = "操作已执行；当前停在禁止截图页面 FLAG_SECURE，无新画面返回，可继续用 back 或 home 离开"
		}
		return actOut{status: actDone, line: fmt.Sprintf("%s -> done (%s)", sp.cmd.raw, msg), touchAfter: touchAfter}
	}
	capRes, decErr := decodeHelperOutput(afterOK)
	if decErr != nil {
		return fallbackPost(api.PhoneFallbackDeployFailed, false)
	}
	capRes.Meta = pMeta
	e.clearFallback(t.ID)
	return finishActionWithRes(base, sp, capRes, touchAfter, noZones)
}

func (e *Engine) runActionFallback(ctx context.Context, t Target, r Runner, base *sessionState, sp actionSpec, preCached *image.RGBA, noZones bool) actOut {
	if sp.checkScreen {
		preImg, preMeta, err := capturePNGViaShell(ctx, t, r)
		if err != nil {
			var se *ScreenStateError
			if !errors.As(err, &se) {
				return actOut{status: actNotRun, err: fmt.Errorf("第 %d 行（%s）未执行：%w", sp.cmd.lineNo, sp.cmd.raw, err)}
			}
			if !(se.State == "screen_off" && sp.allowOff || se.State == "secure" && sp.allowSecure) {
				return actOut{status: actNotRun, err: errors.New(preReasonText(se.State, sp.cmd))}
			}
		} else {
			if preMeta.Locked && preMeta.LockSec && !sp.allowLockS {
				return preBlockWithRes(base, finishFallbackCapture(preImg, preMeta, 1080, 1, true, false), true, noZones, preReasonText("locksec", sp.cmd))
			}
			mismatch := ""
			checkFailed := false
			switch {
			case sp.expectPkg != "" && preMeta.FrontPkg == "":
				checkFailed = true
			case sp.expectPkg != "" && preMeta.FrontPkg != sp.expectPkg:
				mismatch = "front_app:" + preMeta.FrontPkg
			case sp.expectW > 0 && sp.expectH > 0 && !sameOrientation(preImg.Rect.Dx(), preImg.Rect.Dy(), sp.expectW, sp.expectH):
				mismatch = "orient"
			case !sp.force && sp.expectWin != "" && preMeta.FocusWin == "":
				checkFailed = true
			case !sp.force && sp.expectWin != "" && preMeta.FocusWin != sp.expectWin:
				mismatch = "window"
			case !sp.force && sp.patchHex != "":
				rawExp, herr := hex.DecodeString(sp.patchHex)
				if preCached == nil || sp.patchRect.Empty() || herr != nil || len(rawExp) != 256 {
					checkFailed = true
				} else {
					var exp [256]byte
					copy(exp[:], rawExp)
					cur, ok := imgutil.TargetPatchAt(imgutil.ShrinkRGBA(preImg, 1080), sp.patchRect)
					if !ok {
						checkFailed = true
					} else if imgutil.PatchChanged(cur, exp) {
						mismatch = "patch"
					}
				}
			}
			if checkFailed {
				return actOut{status: actNotRun, err: errors.New(preReasonText("check_failed", sp.cmd))}
			}
			if mismatch != "" {
				return preBlockWithRes(base, finishFallbackCapture(preImg, preMeta, 1080, 1, true, false), true, noZones, mismatchReasonText(mismatch, sp.cmd))
			}
		}
	}
	actCtx, cancel := withADBTimeout(ctx, actCmdTimeout)
	out, err := r.Run(actCtx, t.ADBPath, "-s", t.Serial, "shell", shellCmd(fallbackActionShell(sp)))
	cancel()
	return e.handleActionOutput(ctx, t, r, base, sp, preCached, out, err, noZones, false)
}

func (e *Engine) listApps(ctx context.Context, t Target, r Runner, filter string) (string, error) {
	if err := validateSerial(t.Serial); err != nil {
		return "", err
	}
	cctx, cancel := withADBTimeout(ctx, adbCmdTimeout)
	out, err := r.Run(cctx, t.ADBPath, "-s", t.Serial, "shell", "pm list packages -e")
	cancel()
	if err != nil {
		return "", classifyADBError(ctx, t, r, out, err)
	}
	var pkgs []string
	fl := strings.ToLower(filter)
	for _, ln := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		if p := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(ln), "package:")); p != "" && (fl == "" || strings.Contains(strings.ToLower(p), fl)) {
			pkgs = append(pkgs, p)
		}
	}
	slices.Sort(pkgs)
	if len(pkgs) == 0 {
		return "apps count=0", nil
	}
	return fmt.Sprintf("apps count=%d\n%s", len(pkgs), strings.Join(pkgs, "\n")), nil
}

// Exec runs a pre-validated ipo script on phone t, rechecking auth before each line
// and yielding immediately when a human interacts via「小电脑」or hardware touch.
func (e *Engine) Exec(ctx context.Context, t Target, r Runner, sess [sha256.Size]byte, cmds []command, wantImage, noZones, force bool, auth func() error) api.CUResult {
	ps := e.phone(t.ID)
	if err := ps.lock(ctx); err != nil {
		return errorResult(nil, err)
	}
	defer ps.unlock()

	scriptCtx, cancel := context.WithCancel(ctx)
	e.mu.Lock()
	startSeq := ps.humanSeq
	ps.scriptCancel = cancel
	e.mu.Unlock()
	defer func() {
		cancel()
		e.mu.Lock()
		ps.scriptCancel = nil
		e.mu.Unlock()
	}()

	key := cacheKey{session: sess, phoneID: t.ID}
	e.mu.Lock()
	origSnap := cloneSessionState(e.sessions[key])
	e.mu.Unlock()
	shown := cloneSessionState(origSnap)
	latestScreen := cloneSessionState(origSnap)
	var lastFullSnap *sessionState
	var uiTouched, uiInvalidatedNoImg, curMetaTouched bool
	var outLines []string
	var lastImg *image.RGBA
	var lastW, lastH int
	var lastRaw bool
	var lastAct *actionOverlay
	var prevCmd cmdKind

	commitState := func(hasRetImg bool) {
		now := time.Now()
		// Returned full-screen images commit all three baselines (lastFullSnap carries ui* when ui ran last).
		if hasRetImg && lastFullSnap != nil {
			e.commitSessionSnap(key, now, lastFullSnap)
			return
		}
		if !uiTouched && !uiInvalidatedNoImg && !curMetaTouched {
			return
		}
		// Without a returned full-screen image, keep cleanJPEG/marks/frontPkg/focusWin untouched
		// while persisting ui* (always seen by caller) and cur* (live active screen for type/key).
		kept := cloneSessionState(origSnap)
		if uiInvalidatedNoImg {
			clearUIState(kept)
		} else if uiTouched {
			copyUIState(kept, shown)
		}
		if curMetaTouched {
			kept.curPkg, kept.curWin, kept.curOrigW, kept.curOrigH = latestScreen.curPkg, latestScreen.curWin, latestScreen.curOrigW, latestScreen.curOrigH
		}
		e.commitSessionSnap(key, now, kept)
	}
	interrupted := func() bool {
		e.mu.Lock()
		hit := ps.humanSeq != startSeq
		e.mu.Unlock()
		return hit
	}
	buildErr := func(err error) api.CUResult {
		hasRetImg := wantImage && lastImg != nil
		commitState(hasRetImg)
		res := errorResult(outLines, err)
		res.OutW, res.OutH = lastW, lastH
		if hasRetImg {
			attachImage(&res, lastImg, lastRaw)
		}
		return res
	}

	for idx, c := range cmds {
		if auth != nil {
			if err := auth(); err != nil {
				return buildErr(fmt.Errorf("第 %d 行（%s）未执行：%v", c.lineNo, c.raw, err))
			}
		}
		if interrupted() {
			return buildErr(fmt.Errorf("有人在「小电脑」中操作了手机，脚本已停在第 %d 行（%s，该行未执行）", c.lineNo, c.raw))
		}
		now := time.Now()
		lastAct = nil
		var stepErr error
		var touchAfter bool
		var actSt actStatus
		isAct := false
		switch c.kind {
		case cmdShot:
			res, err := e.capture(scriptCtx, t, r, 1080, 80, true, false)
			if err != nil {
				stepErr = err
				break
			}
			snap, img, raw, meta, sErr := buildCaptureSnap(shown, now, res, prevCmd == cmdUI, true, noZones)
			if sErr != nil {
				stepErr = sErr
				break
			}
			shown, latestScreen, lastFullSnap = snap, cloneSessionState(snap), cloneSessionState(snap)
			curMetaTouched = true
			lastImg, lastRaw, lastW, lastH = img, raw, res.OutW, res.OutH
			outLines = append(outLines, meta)

		case cmdZoom:
			var cleanJPEG []byte
			var mRect, bounds image.Rectangle
			var okRect bool
			var zName string
			if c.zoomKind == zoomLabel && len(shown.uiJPEG) > 0 && shown.uiOutW > 0 && shown.uiOutH > 0 {
				if _, _, _, _, sb, uerr := resolveUIPoint(shown, c.label); uerr == nil {
					cleanJPEG, bounds = shown.uiJPEG, image.Rect(0, 0, shown.uiOutW, shown.uiOutH)
					mRect, okRect = centeredBox(bounds, sb, c.size), true
				}
			}
			if !okRect && len(shown.cleanJPEG) > 0 && shown.outW > 0 && shown.outH > 0 {
				cleanJPEG, bounds = shown.cleanJPEG, image.Rect(0, 0, shown.outW, shown.outH)
				switch c.zoomKind {
				case zoomZone:
					mRect, zName, okRect = icu.ZoneRect(bounds, c.zone, 0.08), c.zone.Name, true
				case zoomLabel:
					if r0, ok := shown.marks[c.label]; ok {
						mRect, okRect = centeredBox(bounds, r0, c.size), true
					} else if r0, ok := shown.ui[c.label]; ok {
						mRect, okRect = centeredBox(bounds, r0, c.size), true
					}
				case zoomRect:
					mRect = image.Rect(c.rx, c.ry, c.rx+c.rw, c.ry+c.rh).Intersect(bounds)
					okRect = !mRect.Empty()
				}
			}
			if len(cleanJPEG) == 0 {
				return buildErr(fmt.Errorf("请先执行 shot 获取画面后再 zoom"))
			}
			if !okRect || mRect.Empty() {
				return buildErr(fmt.Errorf("找不到 zoom 目标（请先 shot 或 ui，或检查区域坐标）"))
			}
			decoded, err := jpeg.Decode(bytes.NewReader(cleanJPEG))
			if err != nil {
				return buildErr(fmt.Errorf("解码缓存图片失败: %w", err))
			}
			crop := icu.CropImage(decoded, mRect)
			zoned := icu.AssignZones(crop.Bounds(), uimark.Detect(crop, 100000), 0, zName)
			if shown.marks == nil {
				shown.marks = map[string]image.Rectangle{}
			}
			for _, m := range zoned {
				shown.marks[m.Label] = m.Rect.Add(mRect.Min)
			}
			shown.lastUsed = now
			// zoom returns a crop, never overwrite the full-screen cleanJPEG baseline.
			lastFullSnap = cloneSessionState(shown)
			lastW, lastH = crop.Rect.Dx(), crop.Rect.Dy()
			lastImg, lastRaw = crop, true
			if !noZones {
				lastImg, lastRaw = icu.OverlayZoned(crop, zoned, zName), false
			}
			outLines = append(outLines, fmt.Sprintf("zoom %d,%d,%d,%d -> %dx%d marks=%d", mRect.Min.X, mRect.Min.Y, mRect.Dx(), mRect.Dy(), lastW, lastH, len(zoned)))

		case cmdUI:
			dump, err := e.dumpUI(scriptCtx, t, r)
			if err != nil {
				stepErr = err
				break
			}
			scaleW, scaleH := shown.outW, shown.outH
			if scaleW <= 0 || scaleH <= 0 || !sameOrientation(shown.origW, shown.origH, dump.OrigW, dump.OrigH) {
				scaleW, scaleH = dump.RefOutW, dump.RefOutH
			}
			scaledNodes, scaledMap := scaleUINodes(dump.Nodes, dump.OrigW, dump.OrigH, scaleW, scaleH)
			shown.uiOrig = make(map[string]image.Rectangle, len(dump.Nodes))
			for _, n := range dump.Nodes {
				shown.uiOrig[n.Label] = n.Rect
			}
			shown.uiOrigW, shown.uiOrigH, shown.ui = dump.OrigW, dump.OrigH, scaledMap
			shown.uiJPEG, shown.uiOutW, shown.uiOutH = dump.RefJPEG, dump.RefOutW, dump.RefOutH
			shown.uiPkg, shown.uiWin = dump.Meta.FrontPkg, dump.Meta.FocusWin
			shown.curPkg, shown.curWin, shown.curOrigW, shown.curOrigH = dump.Meta.FrontPkg, dump.Meta.FocusWin, dump.OrigW, dump.OrigH
			latestScreen.curPkg, latestScreen.curWin, latestScreen.curOrigW, latestScreen.curOrigH = dump.Meta.FrontPkg, dump.Meta.FocusWin, dump.OrigW, dump.OrigH
			shown.lastUsed = now
			uiTouched, uiInvalidatedNoImg, curMetaTouched = true, false, true
			if lastFullSnap != nil {
				copyUIState(lastFullSnap, shown)
				lastFullSnap.curPkg, lastFullSnap.curWin, lastFullSnap.curOrigW, lastFullSnap.curOrigH = dump.Meta.FrontPkg, dump.Meta.FocusWin, dump.OrigW, dump.OrigH
			}
			outLines = append(outLines, fmt.Sprintf("ui nodes=%d%s", len(scaledNodes), lockNotice(dump.Meta)))
			for _, n := range scaledNodes {
				outLines = append(outLines, n.Line)
			}

		case cmdApps:
			txt, err := e.listApps(scriptCtx, t, r, c.text)
			if err != nil {
				stepErr = err
				break
			}
			outLines = append(outLines, txt)

		default:
			isAct = true
			sp, preImg, err := e.buildActionSpec(shown, latestScreen, c, force)
			if err != nil {
				return buildErr(err)
			}
			ao := e.runAction(scriptCtx, t, r, latestScreen, sp, preImg, noZones)
			actSt = ao.status
			if ao.snap != nil {
				latestScreen, lastFullSnap = cloneSessionState(ao.snap), cloneSessionState(ao.snap)
				curMetaTouched = true
			}
			if ao.img != nil {
				lastImg, lastRaw, lastW, lastH, lastAct = ao.img, ao.raw, ao.w, ao.h, ao.ov
			}
			if ao.line != "" {
				outLines = append(outLines, ao.line)
			}
			if ao.status != actNotRun && len(shown.uiJPEG) == 0 && len(shown.uiOrig) > 0 {
				// Fallback when no uiJPEG was captured (e.g. minimal fake adb): drop UI labels after one non-unrun action.
				clearUIState(shown)
				uiInvalidatedNoImg = true
			}
			touchAfter, stepErr = ao.touchAfter, ao.err
		}
		if interrupted() {
			hasNext := idx+1 < len(cmds)
			if isAct {
				switch actSt {
				case actDone:
					tail := ""
					if hasNext {
						tail = "，后续命令未执行"
					}
					return buildErr(fmt.Errorf("有人在「小电脑」中操作了手机，第 %d 行（%s）已发出操作%s；请先执行 shot 查看当前屏幕，不要直接重复执行", c.lineNo, c.raw, tail))
				case actUncertain:
					return buildErr(fmt.Errorf("有人在「小电脑」中操作了手机，脚本在第 %d 行（%s）执行途中被中断，无法确认该行操作是否已生效；请先执行 shot 查看当前屏幕，不要直接重复执行", c.lineNo, c.raw))
				default:
					return buildErr(fmt.Errorf("有人在「小电脑」中操作了手机，脚本已停在第 %d 行（%s，该行未执行）", c.lineNo, c.raw))
				}
			}
			if stepErr == nil {
				tail := ""
				if hasNext {
					tail = "，后续命令未执行"
				}
				return buildErr(fmt.Errorf("有人在「小电脑」中操作了手机，第 %d 行（%s）已执行%s", c.lineNo, c.raw, tail))
			}
			return buildErr(fmt.Errorf("有人在「小电脑」中操作了手机，脚本在第 %d 行（%s）执行途中被中断", c.lineNo, c.raw))
		}
		if stepErr != nil {
			return buildErr(stepErr)
		}
		if touchAfter {
			if idx+1 < len(cmds) {
				return buildErr(fmt.Errorf("检测到有人触碰了手机屏幕，脚本已在第 %d 行（%s）后停下，第 %d 行（%s）未执行", c.lineNo, c.raw, cmds[idx+1].lineNo, cmds[idx+1].raw))
			}
			return buildErr(fmt.Errorf("检测到有人触碰了手机屏幕，脚本已在第 %d 行（%s）后停下（无后续未执行行）", c.lineNo, c.raw))
		}
		prevCmd = c.kind
	}

	hasRetImg := wantImage && lastImg != nil
	commitState(hasRetImg)
	res := api.CUResult{OK: true, Text: strings.Join(outLines, "\n"), OutW: lastW, OutH: lastH}
	if lastAct != nil && lastImg != nil && lastW > 0 && lastH > 0 {
		curOrigW, curOrigH := latestScreen.origW, latestScreen.origH
		if curOrigW > 0 && curOrigH > 0 && sameOrientation(lastAct.preW, lastAct.preH, curOrigW, curOrigH) {
			ax, ay := clampCoord(lastAct.origX*lastW/curOrigW, lastW), clampCoord(lastAct.origY*lastH/curOrigH, lastH)
			icu.DrawMarkers(lastImg, nil, &icu.Point{X: ax, Y: ay})
			res.ActionOp, res.ActionX, res.ActionY, res.ActionHasPt = lastAct.op, float64(ax)/float64(lastW), float64(ay)/float64(lastH), true
		}
	}
	if wantImage && lastImg != nil {
		attachImage(&res, lastImg, lastRaw)
	}
	return res
}

func attachImage(res *api.CUResult, img *image.RGBA, raw bool) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80}); err != nil {
		return
	}
	b64 := base64.StdEncoding.EncodeToString(buf.Bytes())
	res.MIME = "image/jpeg"
	if raw {
		res.RawBase64 = b64
	} else {
		res.MarkedBase64 = b64
	}
}

// HumanInput preempts any running agent script or live capture immediately (without ps.sem)
// and returns a language-neutral cause code mapped to internal/fault by the server.
func (e *Engine) HumanInput(ctx context.Context, t Target, r Runner, in api.PhoneInput) (api.CUInputResult, string) {
	switch in.Kind {
	case "tap", "hold", "swipe", "back", "home", "recents", "wake":
	default:
		return api.CUInputResult{OK: false, Error: "unsupported phone input kind"}, "bad_request"
	}
	if err := validateSerial(t.Serial); err != nil {
		return api.CUInputResult{OK: false, Error: "invalid adb serial"}, "bad_serial"
	}
	ps := e.phone(t.ID)
	e.mu.Lock()
	ps.humanSeq++
	if ps.scriptCancel != nil {
		ps.scriptCancel()
	}
	if ps.liveCancel != nil {
		ps.liveCancel()
	}
	e.mu.Unlock()

	cctx, cancel := withADBTimeout(ctx, humanCmdTimeout)
	out, err := r.Run(cctx, t.ADBPath, "-s", t.Serial, "shell", shellCmd(humanInputShell(in)))
	cancel()
	if err != nil {
		cls := classifyADBError(ctx, t, r, out, err)
		var ae *ADBError
		if errors.As(cls, &ae) {
			return api.CUInputResult{OK: false, Error: ae.Message}, ae.Code
		}
		return api.CUInputResult{OK: false, Error: "command failed on phone"}, "phone_command_failed"
	}
	tr := strings.TrimSpace(strings.ReplaceAll(out, "\r\n", "\n"))
	if strings.HasPrefix(tr, "IPO_PRE:") {
		switch strings.TrimSpace(strings.Split(strings.TrimPrefix(tr, "IPO_PRE:"), "\n")[0]) {
		case "screen_off":
			return api.CUInputResult{OK: false, Error: "phone screen is off"}, "phone_screen_off"
		case "secure":
			return api.CUInputResult{OK: false, Error: "touch is blocked on this screen (FLAG_SECURE)"}, "phone_secure"
		case "locksec":
			return api.CUInputResult{OK: false, Error: "phone is locked with a passcode"}, "phone_locked"
		case "no_size":
			return api.CUInputResult{OK: false, Error: "cannot read phone screen resolution"}, "phone_command_failed"
		}
	}
	if !strings.Contains(tr, "IPO_INPUT_OK") {
		return api.CUInputResult{OK: false, Error: "command failed on phone"}, "phone_command_failed"
	}
	return api.CUInputResult{OK: true}, ""
}

// CaptureLiveFrame grabs a single 720px clean frame for the live stream.
// Lock acquisition and each ordinary adb step use adbCmdTimeout, while first-time
// helper push/install get their own longer budgets. Viewer disconnect cancels ctx immediately.
func (e *Engine) CaptureLiveFrame(ctx context.Context, t Target, r Runner) (*image.RGBA, *ScreenStateError, bool, error) {
	liveCtx, liveCancel := context.WithCancel(ctx)
	ps := e.phone(t.ID)
	e.mu.Lock()
	ps.liveCancel = liveCancel
	e.mu.Unlock()
	defer func() {
		liveCancel()
		e.mu.Lock()
		ps.liveCancel = nil
		e.mu.Unlock()
	}()
	lockCtx, lockCancel := withADBTimeout(liveCtx, adbCmdTimeout)
	err := ps.lock(lockCtx)
	lockCancel()
	if err != nil {
		return nil, nil, false, err
	}
	defer ps.unlock()
	res, err := e.capture(liveCtx, t, r, 720, 75, false, true)
	if err != nil {
		var se *ScreenStateError
		if errors.As(err, &se) {
			return nil, se, false, nil
		}
		return nil, nil, false, err
	}
	return res.Img, nil, !res.UsedFB, nil
}

func errorResult(lines []string, err error) api.CUResult {
	msg := err.Error()
	return api.CUResult{OK: false, Text: strings.Join(append(lines, "error: "+msg), "\n"), Error: msg}
}

func centeredBox(bounds, target image.Rectangle, size int) image.Rectangle {
	if size <= 0 {
		size = 640
	}
	if size > bounds.Dx() && size > bounds.Dy() {
		return bounds
	}
	w, h := min(size, bounds.Dx()), min(size, bounds.Dy())
	x0 := min(bounds.Max.X-w, max(bounds.Min.X, (target.Min.X+target.Max.X-w)/2))
	y0 := min(bounds.Max.Y-h, max(bounds.Min.Y, (target.Min.Y+target.Max.Y-h)/2))
	return image.Rect(x0, y0, x0+w, y0+h).Intersect(bounds)
}
