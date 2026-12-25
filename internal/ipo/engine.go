package ipo

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"strings"
	"sync"
	"time"

	"github.com/kumoSleeping/iridium/icu"
	"github.com/kumoSleeping/iridium/icu/uimark"
	"github.com/kumoSleeping/iridium/internal/api"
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
	cleanJPEG []byte
	outW      int
	outH      int
	origW     int
	origH     int
	marks     map[string]image.Rectangle // A1..F12 in clean image coords
	ui        map[string]image.Rectangle // U1..Un in clean/1080-max coords
	uiOrig    map[string]image.Rectangle // U1..Un in original screen coords
	uiOrigW   int
	uiOrigH   int
	lastUsed  time.Time
}

type phoneState struct {
	sem        chan struct{}
	abi        string
	disabled   bool
	retryAfter time.Time
	fallback   string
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
// helper lifecycle, and read-only viewing commands (shot, zoom, ui) plus 1fps live frames.
type Engine struct {
	mu             sync.Mutex
	phones         map[string]*phoneState
	sessions       map[cacheKey]*sessionState
	helperOverride map[string]helperMetaCache
}

func NewEngine() *Engine {
	return &Engine{
		phones:   map[string]*phoneState{},
		sessions: map[cacheKey]*sessionState{},
	}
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

func (e *Engine) embeddedHelper(arch string) (gz []byte, fullHash, hash16 string, ok bool) {
	e.mu.Lock()
	if e.helperOverride != nil {
		if ov, found := e.helperOverride[arch]; found {
			e.mu.Unlock()
			return ov.gz, ov.fullHash, ov.hash16, ov.ok
		}
	}
	e.mu.Unlock()
	return EmbeddedHelper(arch)
}

func (e *Engine) phone(id string) *phoneState {
	e.mu.Lock()
	defer e.mu.Unlock()
	ps, ok := e.phones[id]
	if !ok {
		ps = &phoneState{sem: make(chan struct{}, 1)}
		e.phones[id] = ps
	}
	return ps
}

func (e *Engine) DropPhone(id string) {
	e.mu.Lock()
	defer e.mu.Unlock()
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
	if ps, ok := e.phones[id]; ok {
		return ps.fallback
	}
	return ""
}

func (e *Engine) shouldSkipHelper(id string, now time.Time) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	ps, ok := e.phones[id]
	if !ok {
		return false
	}
	if ps.disabled {
		return true
	}
	return !ps.retryAfter.IsZero() && now.Before(ps.retryAfter)
}

func (e *Engine) cachedABI(id string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if ps, ok := e.phones[id]; ok {
		return ps.abi
	}
	return ""
}

func (e *Engine) setCachedABI(id, arch string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	ps, ok := e.phones[id]
	if !ok {
		ps = &phoneState{sem: make(chan struct{}, 1)}
		e.phones[id] = ps
	}
	ps.abi = arch
}

func (e *Engine) setFallback(id, code string, permanent bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	ps, ok := e.phones[id]
	if !ok {
		ps = &phoneState{sem: make(chan struct{}, 1)}
		e.phones[id] = ps
	}
	ps.fallback = code
	if permanent {
		ps.disabled = true
		ps.retryAfter = time.Time{}
	} else if !ps.disabled {
		ps.retryAfter = time.Now().Add(helperRetryCooldown)
	}
}

func (e *Engine) clearFallback(id string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if ps, ok := e.phones[id]; ok {
		ps.fallback = ""
		ps.disabled = false
		ps.retryAfter = time.Time{}
	}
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
				oldestKey = k
				oldestAt = st.lastUsed
				first = false
			}
		}
		if first {
			break
		}
		delete(e.sessions, oldestKey)
	}
}

// Exec runs a pre-validated read-only ipo script on phone t.
// Only one script or live capture runs on a given phone at a time, and waiting respects ctx.
func (e *Engine) Exec(ctx context.Context, t Target, r Runner, sess [sha256.Size]byte, cmds []command, wantImage, noZones bool) api.CUResult {
	ps := e.phone(t.ID)
	if err := ps.lock(ctx); err != nil {
		return errorResult(nil, err)
	}
	defer ps.unlock()

	key := cacheKey{session: sess, phoneID: t.ID}
	var outLines []string
	var lastImg *image.RGBA
	var lastW, lastH int
	var lastRaw bool
	var prevCmd cmdKind

	for _, c := range cmds {
		now := time.Now()
		switch c.kind {
		case cmdShot:
			res, err := e.capture(ctx, t, r, 1080, 80, true, false)
			if err != nil {
				return errorResult(outLines, err)
			}
			var jbuf bytes.Buffer
			if err := jpeg.Encode(&jbuf, res.Img, &jpeg.Options{Quality: cleanCacheQual}); err != nil {
				return errorResult(outLines, fmt.Errorf("编码缓存图片失败: %w", err))
			}
			zoned := icu.AssignZones(res.Img.Bounds(), res.Marks, 0, "")
			marksMap := make(map[string]image.Rectangle, len(zoned))
			for _, m := range zoned {
				marksMap[m.Label] = m.Rect
			}
			e.mu.Lock()
			st := e.sessions[key]
			hadBase := st != nil && len(st.cleanJPEG) > 0
			if st == nil {
				st = &sessionState{}
				e.sessions[key] = st
			}
			st.cleanJPEG = jbuf.Bytes()
			st.outW, st.outH = res.OutW, res.OutH
			st.origW, st.origH = res.OrigW, res.OrigH
			st.marks = marksMap
			if (!hadBase || prevCmd == cmdUI) && len(st.uiOrig) > 0 && sameOrientation(st.uiOrigW, st.uiOrigH, res.OrigW, res.OrigH) {
				uw, uh := st.uiOrigW, st.uiOrigH
				if uw <= 0 || uh <= 0 {
					uw, uh = res.OrigW, res.OrigH
				}
				rebuilt := make([]uiNode, 0, len(st.uiOrig))
				for lbl, rr := range st.uiOrig {
					rebuilt = append(rebuilt, uiNode{Label: lbl, Rect: rr})
				}
				_, st.ui = scaleUINodes(rebuilt, uw, uh, res.OutW, res.OutH)
			} else {
				st.ui = nil
				st.uiOrig = nil
				st.uiOrigW, st.uiOrigH = 0, 0
			}
			st.lastUsed = now
			e.pruneSessionsLocked(now)
			e.mu.Unlock()

			lastW, lastH = res.OutW, res.OutH
			if noZones {
				lastImg = res.Img
				lastRaw = true
			} else {
				lastImg = icu.OverlayZoned(res.Img, zoned, "")
				lastRaw = false
			}
			meta := fmt.Sprintf("shot %dx%d (orig %dx%d) captures=%d marks=%d", res.OutW, res.OutH, res.OrigW, res.OrigH, res.Captures, len(zoned))
			if !res.Settled {
				meta += " state=still_moving (画面仍在变化，已返回最新一帧)"
			}
			if res.Locked {
				if res.LockSec {
					meta += " state=locked (手机处于锁屏界面且已设锁屏密码，当前仅查看不解锁)"
				} else {
					meta += " state=locked (手机处于锁屏界面，当前仅查看不解锁)"
				}
			}
			if res.UsedFB {
				meta += " backend=screencap"
			}
			outLines = append(outLines, meta)

		case cmdZoom:
			e.mu.Lock()
			st := e.sessions[key]
			var cleanJPEG []byte
			var mRect image.Rectangle
			var okRect bool
			var zName string
			var bounds image.Rectangle
			if st != nil && len(st.cleanJPEG) > 0 && st.outW > 0 && st.outH > 0 {
				st.lastUsed = now
				cleanJPEG = st.cleanJPEG
				bounds = image.Rect(0, 0, st.outW, st.outH)
				switch c.zoomKind {
				case zoomZone:
					mRect = icu.ZoneRect(bounds, c.zone, 0.08)
					zName = c.zone.Name
					okRect = !mRect.Empty()
				case zoomLabel:
					if r0, ok := st.marks[c.label]; ok {
						mRect = centeredBox(bounds, r0, c.size)
						okRect = !mRect.Empty()
					} else if r0, ok := st.ui[c.label]; ok {
						mRect = centeredBox(bounds, r0, c.size)
						okRect = !mRect.Empty()
					}
				case zoomRect:
					mRect = image.Rect(c.rx, c.ry, c.rx+c.rw, c.ry+c.rh).Intersect(bounds)
					okRect = !mRect.Empty()
				}
			}
			e.mu.Unlock()
			if len(cleanJPEG) == 0 {
				return errorResult(outLines, fmt.Errorf("请先执行 shot 获取画面后再 zoom"))
			}
			if !okRect {
				return errorResult(outLines, fmt.Errorf("找不到 zoom 目标（请先 shot 或 ui，或检查区域坐标）"))
			}
			decoded, err := jpeg.Decode(bytes.NewReader(cleanJPEG))
			if err != nil {
				return errorResult(outLines, fmt.Errorf("解码缓存图片失败: %w", err))
			}
			crop := icu.CropImage(decoded, mRect)
			marks := uimark.Detect(crop, 100000)
			zoned := icu.AssignZones(crop.Bounds(), marks, 0, zName)
			lastW, lastH = crop.Rect.Dx(), crop.Rect.Dy()
			if noZones {
				lastImg = crop
				lastRaw = true
			} else {
				lastImg = icu.OverlayZoned(crop, zoned, zName)
				lastRaw = false
			}
			outLines = append(outLines, fmt.Sprintf("zoom %d,%d,%d,%d -> %dx%d marks=%d", mRect.Min.X, mRect.Min.Y, mRect.Dx(), mRect.Dy(), lastW, lastH, len(zoned)))

		case cmdUI:
			dump, err := dumpUI(ctx, t, r)
			if err != nil {
				return errorResult(outLines, err)
			}
			e.mu.Lock()
			st := e.sessions[key]
			if st == nil {
				st = &sessionState{}
				e.sessions[key] = st
			}
			if !sameOrientation(st.origW, st.origH, dump.OrigW, dump.OrigH) {
				st.cleanJPEG = nil
				st.outW, st.outH = 0, 0
				st.origW, st.origH = 0, 0
				st.marks = nil
			}
			targetW, targetH := st.outW, st.outH
			scaledNodes, scaledMap := scaleUINodes(dump.Nodes, dump.OrigW, dump.OrigH, targetW, targetH)
			st.uiOrig = make(map[string]image.Rectangle, len(dump.Nodes))
			for _, n := range dump.Nodes {
				st.uiOrig[n.Label] = n.Rect
			}
			st.uiOrigW, st.uiOrigH = dump.OrigW, dump.OrigH
			st.ui = scaledMap
			st.lastUsed = now
			e.pruneSessionsLocked(now)
			e.mu.Unlock()
			hdr := fmt.Sprintf("ui nodes=%d", len(scaledNodes))
			if dump.Locked {
				if dump.LockSec {
					hdr += " state=locked (手机处于锁屏界面且已设锁屏密码，当前仅查看不解锁)"
				} else {
					hdr += " state=locked (手机处于锁屏界面，当前仅查看不解锁)"
				}
			}
			outLines = append(outLines, hdr)
			for _, n := range scaledNodes {
				outLines = append(outLines, n.Line)
			}
		}
		prevCmd = c.kind
	}

	res := api.CUResult{
		OK:   true,
		Text: strings.Join(outLines, "\n"),
		OutW: lastW,
		OutH: lastH,
	}
	if wantImage && lastImg != nil {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, lastImg, &jpeg.Options{Quality: 80}); err != nil {
			return errorResult(outLines, fmt.Errorf("编码图片失败: %w", err))
		}
		b64 := base64.StdEncoding.EncodeToString(buf.Bytes())
		res.MIME = "image/jpeg"
		if lastRaw {
			res.RawBase64 = b64
		} else {
			res.MarkedBase64 = b64
		}
	}
	return res
}

// CaptureLiveFrame grabs a single 720px clean frame for the read-only live stream.
// Lock acquisition and each ordinary adb step use adbCmdTimeout, while first-time
// helper push/install get their own longer budgets. Viewer disconnect cancels ctx immediately.
func (e *Engine) CaptureLiveFrame(ctx context.Context, t Target, r Runner) (*image.RGBA, *ScreenStateError, error) {
	lockCtx, lockCancel := withADBTimeout(ctx, adbCmdTimeout)
	ps := e.phone(t.ID)
	err := ps.lock(lockCtx)
	lockCancel()
	if err != nil {
		return nil, nil, err
	}
	defer ps.unlock()

	res, err := e.capture(ctx, t, r, 720, 75, false, true)
	if err != nil {
		var se *ScreenStateError
		if errors.As(err, &se) {
			return nil, se, nil
		}
		return nil, nil, err
	}
	return res.Img, nil, nil
}

func errorResult(lines []string, err error) api.CUResult {
	msg := err.Error()
	lines = append(lines, "error: "+msg)
	return api.CUResult{
		OK:    false,
		Text:  strings.Join(lines, "\n"),
		Error: msg,
	}
}

func centeredBox(bounds, target image.Rectangle, size int) image.Rectangle {
	if size <= 0 {
		size = 640
	}
	if size > bounds.Dx() && size > bounds.Dy() {
		return bounds
	}
	w := min(size, bounds.Dx())
	h := min(size, bounds.Dy())
	cx := (target.Min.X + target.Max.X) / 2
	cy := (target.Min.Y + target.Max.Y) / 2
	x0 := cx - w/2
	y0 := cy - h/2
	if x0 < bounds.Min.X {
		x0 = bounds.Min.X
	}
	if y0 < bounds.Min.Y {
		y0 = bounds.Min.Y
	}
	if x0+w > bounds.Max.X {
		x0 = bounds.Max.X - w
	}
	if y0+h > bounds.Max.Y {
		y0 = bounds.Max.Y - h
	}
	return image.Rect(x0, y0, x0+w, y0+h).Intersect(bounds)
}
