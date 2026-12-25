package ipo

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/icu/uimark"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/ipo/imgutil"
)

const (
	helperDir            = "/data/local/tmp"
	helperPrefix         = "iridium-ipo-"
	helperTempPre        = ".iridium-ipo-"
	adbCmdTimeout        = 10 * time.Second
	actCmdTimeout        = 15 * time.Second
	uiCmdTimeout         = 10 * time.Second
	humanCmdTimeout      = 5 * time.Second
	helperPushTimeout    = 45 * time.Second
	helperInstallTimeout = 15 * time.Second
)

var serialPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)

// ErrNoWriteRoot indicates a remote computer forbids writing temp files (--roots none).
var ErrNoWriteRoot = errors.New("no_write_root") // internal: triggers screencap fallback, never returned to callers

var errBadDeployHash = errors.New("deploy_hash_mismatch") // internal: triggers permanent screencap fallback, never returned to callers

// ScreenStateError describes a non-fatal phone display state (screen_off or secure).
// It never changes the phone's connectivity state in GET /v1/internal/phones.
type ScreenStateError struct {
	State   string // "screen_off" or "secure"
	Message string
	Clear   bool
}

func (e *ScreenStateError) Error() string { return e.Message }

// ADBError carries a language-neutral failure code matching Step 1 phone states
// (plus "timeout") and a Chinese message for CLI/tool output.
type ADBError struct {
	Code    string
	Message string
}

func (e *ADBError) Error() string { return e.Message }

// ErrorClassifier lets a Runner classify a failed adb command only after failure
// (keeping successful captures free of extra probe commands).
type ErrorClassifier interface {
	ClassifyError(ctx context.Context, t Target, out string, err error) (code string, msg string)
}

func classifyADBError(ctx context.Context, t Target, r Runner, out string, err error) error {
	if err == nil {
		return nil
	}
	if ctx.Err() != nil && errors.Is(ctx.Err(), context.Canceled) {
		return ctx.Err()
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &ADBError{Code: "timeout", Message: "手机响应超时"}
	}
	if c, ok := r.(ErrorClassifier); ok {
		if code, msg := c.ClassifyError(ctx, t, out, err); msg != "" {
			return &ADBError{Code: code, Message: msg}
		}
	}
	return err
}

// Runner executes adb commands and pushes the gzipped helper to a phone via the owning computer.
type Runner interface {
	Run(ctx context.Context, adbPath string, args ...string) (string, error)
	PushHelper(ctx context.Context, adbPath, serial string, gz []byte, remoteGzPath string) error
}

// Target identifies a phone and its adb configuration.
type Target struct {
	ID, Name, Serial, ADBPath string
}

type helperMeta struct {
	OrigW    int      `json:"origW"`
	OrigH    int      `json:"origH"`
	OutW     int      `json:"outW"`
	OutH     int      `json:"outH"`
	Captures int      `json:"captures"`
	Settled  bool     `json:"settled"`
	Marks    [][4]int `json:"marks"`
}

type screenMeta struct {
	Locked, LockSec    bool
	FrontPkg, FocusWin string
	CurW, CurH         int
}

type captureResult struct {
	Img                  *image.RGBA
	OrigW, OrigH         int
	OutW, OutH, Captures int
	Settled, UsedFB      bool
	Marks                []image.Rectangle
	Meta                 screenMeta
}

// shellCmd encodes script in base64 so no double quotes, single quotes, newlines, or
// shell metacharacters are passed through adb argv (Windows PowerShell 5.1 strips double quotes).
func shellCmd(script string) string {
	return "echo " + base64.StdEncoding.EncodeToString([]byte(script)) + " | base64 -d | sh"
}

func withADBTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if dl, ok := ctx.Deadline(); ok && time.Until(dl) <= d {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, d)
}

// screenCheckBody prints IPO_STATE:screen_off, IPO_STATE:secure, IPO_LOCKED:secure,
// IPO_LOCKED:1, IPO_FRONT_PKG, IPO_FOCUS_WIN, and IPO_CUR_SIZE. It reads both
// dumpsys window windows and displays (Android 14 places focus/app in displays) and
// matches only real Window #N block headers so property lines never clobber the active
// block; any visible on-screen window carrying FLAG_SECURE triggers SECURE even when unfocused.
const screenCheckBody = `
wake=$(dumpsys power 2>/dev/null | grep -m1 'mWakefulness=' | sed 's/.*mWakefulness=//; s/[^A-Za-z].*//')
if [ -n "$wake" ] && [ "$wake" != "Awake" ]; then echo "IPO_STATE:screen_off"; else
{ dumpsys window windows 2>/dev/null; printf '\n__IPO_DISPLAYS__\n'; dumpsys window displays 2>/dev/null; printf '\n__IPO_POLICY__\n'; dumpsys window policy 2>/dev/null; } | awk '
  function flush() { if (cur != "" && (vis || (!saw_vis && surf)) && sec) any_sec=1; cur=""; vis=0; saw_vis=0; surf=0; sec=0 }
  function win_tok(l, s) { if (match(l, /Window\{[^ }]+/)) { s=substr(l, RSTART+7, RLENGTH-7); if (s!="null") return s } return "" }
  function pkg_of(l) { if (match(l, /[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+[\/]/)) return substr(l, RSTART, RLENGTH-1); return "" }
  /^__IPO_DISPLAYS__$/ { flush(); sect=1; next }
  /^__IPO_POLICY__$/ { flush(); sect=2; next }
  sect==0 && /^[[:space:]]*Window #[0-9]+ Window\{/ { flush(); cur=$0; next }
  sect==0 && cur!="" && /isOnScreen=|isVisible=/ { saw_vis=1; if ($0~/isOnScreen=true/ || $0~/isVisible=true/) vis=1 }
  sect==0 && cur!="" && /mHasSurface=true/ { surf=1 }
  sect==0 && cur!="" && (/fl=.*SECURE/ || /FLAG_SECURE/) { sec=1 }
  (sect==0 || sect==1) && /mCurrentFocus=Window\{/ { t=win_tok($0); if (t!="") fwin=t; p=pkg_of($0); if (p!="") fpkg=p }
  (sect==0 || sect==1) && /mFocusedApp=ActivityRecord\{/ { p=pkg_of($0); if (p!="") apkg=p }
  sect==1 && csize=="" && /cur=[0-9]+x[0-9]+/ { if (match($0, /cur=[0-9]+x[0-9]+/)) csize=substr($0, RSTART+4, RLENGTH-4) }
  sect==2 && /mShowingLockscreen=true|mDreamingLockscreen=true|isStatusBarKeyguard=true|isKeyguardShowing=true/ { lock=1 }
  sect==2 && /KeyguardStateMonitor|KeyguardServiceDelegate/ { inkg=1; next }
  sect==2 && inkg && /^[[:space:]]{0,4}[^[:space:]]/ { inkg=0 }
  sect==2 && inkg && /showing=true/ { lock=1 }
  sect==2 && inkg && /secure=true/ { lsec=1 }
  END {
    flush()
    if (any_sec) print "IPO_STATE:secure"
    else if (lock) print (lsec ? "IPO_LOCKED:secure" : "IPO_LOCKED:1")
    pkg=(apkg!="" ? apkg : fpkg)
    if (pkg!="") print "IPO_FRONT_PKG:" pkg
    if (fwin!="") print "IPO_FOCUS_WIN:" fwin
    if (csize!="") print "IPO_CUR_SIZE:" csize
  }
'
fi`

const screenCheckShell = `
_ipo_st=$(
` + screenCheckBody + `
)
[ -n "$_ipo_st" ] && echo "$_ipo_st"
case "$_ipo_st" in *IPO_STATE:screen_off*|*IPO_STATE:secure*) exit 0 ;; esac
`

func validateSerial(serial string) error {
	if !serialPattern.MatchString(serial) {
		return fmt.Errorf("无效的手机序列号")
	}
	return nil
}

func randomToken() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func bool01(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func shQuoteSingle(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }

func stripWS(s string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			return -1
		}
		return r
	}, s)
}

func splitPercentS(s string) []string {
	var parts []string
	for {
		i := strings.Index(s, "%s")
		if i < 0 {
			if s != "" {
				parts = append(parts, s)
			}
			return parts
		}
		parts, s = append(parts, s[:i+1]), s[i+1:]
	}
}

func helperRunShell(hash16, fullHash string, width, quality int, settle, noMarks bool) string {
	dest := helperDir + "/" + helperPrefix + hash16
	flags := fmt.Sprintf("-w %d -q %d", width, quality)
	if settle {
		flags += " -settle -wait-ms 2500"
	}
	if noMarks {
		flags += " -no-marks"
	}
	return fmt.Sprintf(`
H=%s
if [ -x "$H" ] && [ "$(sha256sum "$H" 2>/dev/null | cut -d' ' -f1)" = "%s" ]; then
  SFILE=%s/.iridium-ipo-st.$$; EFILE=%s/.iridium-ipo-err.$$
  trap 'rm -f "$SFILE" "$EFILE"' EXIT
  (
%s
  ) > "$SFILE" &
  SPID=$!; OUT=$("$H" %s 2>"$EFILE"); RC=$?; wait "$SPID"
  ST=$(cat "$SFILE" 2>/dev/null); ERR=$(cat "$EFILE" 2>/dev/null); rm -f "$SFILE" "$EFILE"
  case "$ST" in *IPO_STATE:screen_off*) echo "IPO_STATE:screen_off"; exit 0 ;; *IPO_STATE:secure*) echo "IPO_STATE:secure"; exit 0 ;; esac
  if [ "$RC" -ne 0 ]; then
    case "$RC:$ERR" in 126:*|*"Permission denied"*|*"Operation not permitted"*|*"not executable"*|*"cannot execute"*) echo "IPO_HELPER_EXEC_DENIED" ;; *) echo "IPO_HELPER_FAIL:$RC" ;; esac
    exit 1
  fi
  [ -n "$ST" ] && echo "$ST"; echo "IPO_HELPER_OK"; echo "$OUT"; exit 0
fi
`+screenCheckShell+"echo IPO_NEED_HELPER\n", dest, fullHash, helperDir, helperDir, screenCheckBody, flags)
}

func parseScreenMeta(out string) (rest string, meta screenMeta, stateErr *ScreenStateError) {
	lines := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	for i, ln := range lines {
		l := strings.TrimSpace(ln)
		switch {
		case l == "":
		case l == "IPO_STATE:screen_off":
			return "", meta, &ScreenStateError{State: "screen_off", Message: "手机屏幕已关闭（可执行 wake 点亮屏幕，不会自动解锁）", Clear: true}
		case l == "IPO_STATE:secure":
			return "", meta, &ScreenStateError{State: "secure", Message: "当前页面禁止截图（FLAG_SECURE）", Clear: true}
		case l == "IPO_LOCKED:secure":
			meta.Locked, meta.LockSec = true, true
		case l == "IPO_LOCKED:1":
			meta.Locked = true
		case strings.HasPrefix(l, "IPO_FRONT_PKG:"):
			meta.FrontPkg = strings.TrimPrefix(l, "IPO_FRONT_PKG:")
		case strings.HasPrefix(l, "IPO_FOCUS_WIN:"):
			meta.FocusWin = strings.TrimPrefix(l, "IPO_FOCUS_WIN:")
		case strings.HasPrefix(l, "IPO_CUR_SIZE:"):
			if a, b, ok := strings.Cut(strings.TrimPrefix(l, "IPO_CUR_SIZE:"), "x"); ok {
				if w, h := atoiPos(a), atoiPos(b); w > 0 && h > 0 {
					meta.CurW, meta.CurH = w, h
				}
			}
		default:
			return strings.Join(lines[i:], "\n"), meta, nil
		}
	}
	return "", meta, nil
}

func atoiPos(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func decodeHelperOutput(rest string) (*captureResult, error) {
	lines := strings.Split(strings.TrimSpace(rest), "\n")
	if len(lines) < 2 {
		return nil, fmt.Errorf("小程序输出不完整")
	}
	var meta helperMeta
	if err := json.Unmarshal([]byte(strings.TrimSpace(lines[0])), &meta); err != nil {
		return nil, fmt.Errorf("解析小程序元数据失败: %w", err)
	}
	jpegBytes, err := base64.StdEncoding.DecodeString(stripWS(strings.Join(lines[1:], "")))
	if err != nil {
		return nil, fmt.Errorf("解码小程序图片失败: %w", err)
	}
	src, err := jpeg.Decode(bytes.NewReader(jpegBytes))
	if err != nil {
		return nil, fmt.Errorf("解析小程序 JPEG 失败: %w", err)
	}
	rgba := toRGBA(src)
	marks := make([]image.Rectangle, 0, len(meta.Marks))
	for _, m := range meta.Marks {
		if m[2] > m[0] && m[3] > m[1] {
			marks = append(marks, image.Rect(m[0], m[1], m[2], m[3]))
		}
	}
	return &captureResult{Img: rgba, OrigW: meta.OrigW, OrigH: meta.OrigH, OutW: rgba.Rect.Dx(), OutH: rgba.Rect.Dy(), Captures: meta.Captures, Settled: meta.Settled, Marks: marks}, nil
}

func (e *Engine) fallbackFromError(ctx context.Context, t Target, r Runner, width int, settle, noMarks bool, code string, permanent bool) (*captureResult, error) {
	e.setFallback(t.ID, code, permanent)
	return e.captureFallback(ctx, t, r, width, settle, noMarks)
}

func (e *Engine) handleHelperRun(ctx context.Context, t Target, r Runner, out string, runErr error, width int, settle, noMarks, afterDeploy bool) (*captureResult, bool, error) {
	rest, meta, stateErr := parseScreenMeta(out)
	if runErr != nil {
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		if stateErr != nil {
			return nil, false, stateErr
		}
		tr := strings.TrimSpace(rest)
		if strings.HasPrefix(tr, "IPO_HELPER_EXEC_DENIED") || afterDeploy || strings.HasPrefix(tr, "IPO_HELPER_FAIL:") {
			code, perm := api.PhoneFallbackDeployFailed, false
			if strings.HasPrefix(tr, "IPO_HELPER_EXEC_DENIED") {
				code, perm = api.PhoneFallbackExecDenied, true
			}
			res, fbErr := e.fallbackFromError(ctx, t, r, width, settle, noMarks, code, perm)
			if res != nil && !res.Meta.Locked && meta.Locked {
				res.Meta.Locked, res.Meta.LockSec = meta.Locked, meta.LockSec
			}
			return res, false, fbErr
		}
		return nil, false, classifyADBError(ctx, t, r, out, runErr)
	}
	if stateErr != nil {
		return nil, false, stateErr
	}
	trimmed := strings.TrimSpace(rest)
	if strings.HasPrefix(trimmed, "IPO_HELPER_OK") {
		res, err := decodeHelperOutput(strings.TrimPrefix(trimmed, "IPO_HELPER_OK"))
		if err != nil {
			fb, fbErr := e.fallbackFromError(ctx, t, r, width, settle, noMarks, api.PhoneFallbackDeployFailed, false)
			return fb, false, fbErr
		}
		res.Meta = meta
		e.clearFallback(t.ID)
		return res, false, nil
	}
	if !afterDeploy && strings.HasPrefix(trimmed, "IPO_NEED_HELPER") {
		return nil, true, nil
	}
	if afterDeploy {
		fb, fbErr := e.fallbackFromError(ctx, t, r, width, settle, noMarks, api.PhoneFallbackDeployFailed, false)
		return fb, false, fbErr
	}
	return nil, false, fmt.Errorf("未预期的屏幕检测响应")
}

func (e *Engine) ensureHelperInfo(ctx context.Context, t Target, r Runner) (gz []byte, fullHash, hash16 string, skip bool, err error) {
	if e.shouldSkipHelper(t.ID, time.Now()) {
		return nil, "", "", true, nil
	}
	arch := e.cachedABI(t.ID)
	if arch == "" {
		_, _, _, hasArm := e.embeddedHelper("arm64")
		_, _, _, hasAmd := e.embeddedHelper("amd64")
		if !hasArm && !hasAmd {
			e.setFallback(t.ID, api.PhoneFallbackNotBuilt, true)
			return nil, "", "", true, nil
		}
		abiCtx, cancel := withADBTimeout(ctx, adbCmdTimeout)
		abiOut, abiErr := r.Run(abiCtx, t.ADBPath, "-s", t.Serial, "shell", "getprop ro.product.cpu.abi")
		cancel()
		if abiErr != nil {
			return nil, "", "", false, classifyADBError(ctx, t, r, abiOut, abiErr)
		}
		var code string
		if arch, code = HelperABI(abiOut); arch == "" {
			e.setFallback(t.ID, code, true)
			return nil, "", "", true, nil
		}
		e.setCachedABI(t.ID, arch)
	}
	gz, fullHash, hash16, ok := e.embeddedHelper(arch)
	if !ok {
		e.setFallback(t.ID, api.PhoneFallbackNotBuilt, true)
		return nil, "", "", true, nil
	}
	return gz, fullHash, hash16, false, nil
}

func (e *Engine) capture(ctx context.Context, t Target, r Runner, width, quality int, settle, noMarks bool) (*captureResult, error) {
	if err := validateSerial(t.Serial); err != nil {
		return nil, err
	}
	gz, fullHash, hash16, skip, err := e.ensureHelperInfo(ctx, t, r)
	if err != nil {
		return nil, err
	}
	if skip {
		return e.captureFallback(ctx, t, r, width, settle, noMarks)
	}
	runShell := shellCmd(helperRunShell(hash16, fullHash, width, quality, settle, noMarks))
	run := func(after bool) (*captureResult, bool, error) {
		cctx, cancel := withADBTimeout(ctx, adbCmdTimeout)
		out, rerr := r.Run(cctx, t.ADBPath, "-s", t.Serial, "shell", runShell)
		cancel()
		return e.handleHelperRun(ctx, t, r, out, rerr, width, settle, noMarks, after)
	}
	res, needDeploy, err := run(false)
	if !needDeploy {
		return res, err
	}
	if err := e.deployOrFallback(ctx, t, r, gz, hash16, fullHash); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		return e.captureFallback(ctx, t, r, width, settle, noMarks)
	}
	res2, _, err2 := run(true)
	return res2, err2
}

func (e *Engine) deployOrFallback(ctx context.Context, t Target, r Runner, gz []byte, hash16, fullHash string) error {
	err := deployHelper(ctx, t, r, gz, hash16, fullHash)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	code, perm := api.PhoneFallbackDeployFailed, false
	if errors.Is(err, ErrNoWriteRoot) {
		code, perm = api.PhoneFallbackNoWriteRoot, true
	} else if errors.Is(err, errBadDeployHash) {
		perm = true
	}
	e.setFallback(t.ID, code, perm)
	return err
}

func deployHelper(ctx context.Context, t Target, r Runner, gz []byte, hash16, fullHash string) error {
	tok := randomToken()
	tmpGz := fmt.Sprintf("%s/%s%s.tmp.%s.gz", helperDir, helperTempPre, hash16, tok)
	tmpBin := fmt.Sprintf("%s/%s%s.tmp.%s", helperDir, helperTempPre, hash16, tok)
	dest := fmt.Sprintf("%s/%s%s", helperDir, helperPrefix, hash16)
	pushCtx, pushCancel := withADBTimeout(ctx, helperPushTimeout)
	err := r.PushHelper(pushCtx, t.ADBPath, t.Serial, gz, tmpGz)
	pushCancel()
	if err != nil {
		return err
	}
	script := fmt.Sprintf(`set -e
TMPGZ=%s; TMPBIN=%s; DEST=%s
trap 'rm -f "$TMPGZ" "$TMPBIN"' EXIT
gzip -dc "$TMPGZ" > "$TMPBIN"; rm -f "$TMPGZ"
SUM=$(sha256sum "$TMPBIN" 2>/dev/null | cut -d' ' -f1)
if [ "$SUM" != "%s" ]; then echo "IPO_BAD_HASH:$SUM"; exit 42; fi
chmod 0755 "$TMPBIN"; mv -f "$TMPBIN" "$DEST"
for f in %s/%s* %s/%s*; do [ -e "$f" ] && [ "$f" != "$DEST" ] && rm -f "$f" || true; done
echo "IPO_DEPLOYED"`, tmpGz, tmpBin, dest, fullHash, helperDir, helperPrefix, helperDir, helperTempPre)
	shCtx, shCancel := withADBTimeout(ctx, helperInstallTimeout)
	out, err := r.Run(shCtx, t.ADBPath, "-s", t.Serial, "shell", shellCmd(script))
	shCancel()
	if strings.Contains(out, "IPO_BAD_HASH:") {
		return errBadDeployHash
	}
	if err != nil {
		return err
	}
	if !strings.Contains(out, "IPO_DEPLOYED") {
		return fmt.Errorf("deploy incomplete")
	}
	return nil
}

// CleanupHelper removes any iridium-ipo-* helper binaries and leftover temp files from a phone.
// Errors are intentionally ignored by callers (e.g. phone offline during deletion).
func CleanupHelper(ctx context.Context, t Target, r Runner) {
	if validateSerial(t.Serial) != nil {
		return
	}
	cctx, cancel := withADBTimeout(ctx, 5*time.Second)
	defer cancel()
	_, _ = r.Run(cctx, t.ADBPath, "-s", t.Serial, "shell", shellCmd(fmt.Sprintf("rm -f %s/%s* %s/%s* 2>/dev/null || true", helperDir, helperPrefix, helperDir, helperTempPre)))
}

func (e *Engine) captureFallback(ctx context.Context, t Target, r Runner, width int, settle, noMarks bool) (*captureResult, error) {
	img, meta, err := capturePNGViaShell(ctx, t, r)
	if err != nil {
		return nil, err
	}
	captures, settled := 1, true
	if settle {
		deadline, ok := time.Now().Add(2500*time.Millisecond), false
		for {
			stepStart := time.Now()
			next, m2, err2 := capturePNGViaShell(ctx, t, r)
			if err2 != nil {
				var se *ScreenStateError
				if errors.As(err2, &se) {
					return nil, err2
				}
				break
			}
			meta, captures = m2, captures+1
			if imgutil.FramesAlike(img, next) {
				img, ok = next, true
				break
			}
			img = next
			if time.Now().After(deadline) {
				break
			}
			if rem := min(150*time.Millisecond-time.Since(stepStart), time.Until(deadline)); rem > 0 {
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(rem):
				}
			}
		}
		settled = ok
	}
	return finishFallbackCapture(img, meta, width, captures, settled, noMarks), nil
}

func finishFallbackCapture(img *image.RGBA, meta screenMeta, width, captures int, settled, noMarks bool) *captureResult {
	origW, origH := img.Rect.Dx(), img.Rect.Dy()
	var rawMarks []image.Rectangle
	if !noMarks {
		rawMarks = uimark.Detect(img, 100000)
	}
	outImg := imgutil.ShrinkRGBA(img, width)
	outW, outH := outImg.Rect.Dx(), outImg.Rect.Dy()
	return &captureResult{Img: outImg, OrigW: origW, OrigH: origH, OutW: outW, OutH: outH, Captures: captures, Settled: settled, Marks: imgutil.ScaleRects(rawMarks, origW, origH, outW, outH), Meta: meta, UsedFB: true}
}

func capturePNGViaShell(ctx context.Context, t Target, r Runner) (*image.RGBA, screenMeta, error) {
	cctx, cancel := withADBTimeout(ctx, adbCmdTimeout)
	out, err := r.Run(cctx, t.ADBPath, "-s", t.Serial, "shell", shellCmd(screenCheckShell+"echo IPO_PNG_START\nscreencap -p | base64\n"))
	cancel()
	if err != nil {
		return nil, screenMeta{}, classifyADBError(ctx, t, r, out, err)
	}
	rest, meta, stateErr := parseScreenMeta(out)
	if stateErr != nil {
		return nil, meta, stateErr
	}
	_, after, ok := strings.Cut(rest, "IPO_PNG_START")
	if !ok {
		return nil, meta, fmt.Errorf("系统截图输出不完整")
	}
	return decodePNG(after, meta)
}

func decodePNG(after string, meta screenMeta) (*image.RGBA, screenMeta, error) {
	data, err := base64.StdEncoding.DecodeString(stripWS(after))
	if err != nil {
		return nil, meta, fmt.Errorf("解码系统截图失败: %w", err)
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, meta, fmt.Errorf("解析系统截图 PNG 失败: %w", err)
	}
	return toRGBA(src), meta, nil
}

func toRGBA(src image.Image) *image.RGBA {
	if r, ok := src.(*image.RGBA); ok && r.Rect.Min == (image.Point{}) {
		return r
	}
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst
}

type actionSpec struct {
	cmd                                command
	actionShell, expectPkg, expectWin  string
	delayMs, expectW, expectH          int
	checkScreen, allowOff, allowSecure bool
	allowLockS, isOpen, force, hasPt   bool
	patchRect                          image.Rectangle
	patchHex, actOp                    string
	actOrigX, actOrigY                 int
}

func buildActionShell(c command, x1, y1, x2, y2 int) string {
	switch c.kind {
	case cmdTap:
		if c.double {
			return fmt.Sprintf("input tap %d %d && sleep 0.1 && input tap %d %d", x1, y1, x1, y1)
		}
		return fmt.Sprintf("input tap %d %d", x1, y1)
	case cmdHold:
		return fmt.Sprintf("input swipe %d %d %d %d %d", x1, y1, x1, y1, c.ms)
	case cmdSwipe, cmdScroll:
		return fmt.Sprintf("input swipe %d %d %d %d %d", x1, y1, x2, y2, c.ms)
	case cmdType:
		parts := splitPercentS(c.text)
		lines := make([]string, len(parts))
		for i, ch := range parts {
			lines[i] = fmt.Sprintf("CHUNK=$(printf '%%s' '%s' | base64 -d); input text \"$CHUNK\"", base64.StdEncoding.EncodeToString([]byte(ch)))
		}
		return strings.Join(lines, "\n")
	case cmdBack:
		return "input keyevent 4"
	case cmdHome:
		return "input keyevent 3"
	case cmdRecents:
		return "input keyevent 187"
	case cmdKey:
		return fmt.Sprintf("input keyevent %d", c.keyCode)
	case cmdWake:
		return "input keyevent 224"
	case cmdOpen:
		return fmt.Sprintf(`comp=$(cmd package resolve-activity --brief -c android.intent.category.LAUNCHER %s 2>/dev/null | tail -n 1)
case "$comp" in */*) am start -n "$comp" >/dev/null 2>&1 || true ;; *) monkey -p %s -c android.intent.category.LAUNCHER 1 >/dev/null 2>&1 || true ;; esac`, c.pkg, c.pkg)
	}
	return "true"
}

func stateGateShell(sp actionSpec, lockImgCmd string) string {
	return fmt.Sprintf(`case "$ST" in
  *IPO_STATE:screen_off*) [ "%s" != "1" ] && { echo "IPO_PRE:screen_off"; exit 0; } ;;
  *IPO_STATE:secure*) [ "%s" != "1" ] && { echo "IPO_PRE:secure"; exit 0; } ;;
  *IPO_LOCKED:secure*) [ "%s" != "1" ] && { echo "IPO_PRE:locksec"; %s exit 0; } ;;
esac`, bool01(sp.allowOff), bool01(sp.allowSecure), bool01(sp.allowLockS), lockImgCmd)
}

func touchTrapPrelude(extraFiles string) string {
	return fmt.Sprintf(`TFILE=%s/.iridium-ipo-touch.$$; PFILE=%s/.iridium-ipo-gp.$$; TPID=""
cleanup() {
  trap - EXIT HUP INT TERM PIPE
  if [ -n "$TPID" ]; then pkill -P "$TPID" 2>/dev/null; kill "$TPID" 2>/dev/null; wait "$TPID" 2>/dev/null; TPID=""; fi
  rm -f "$TFILE" "$PFILE" %s
}
trap cleanup EXIT
trap 'cleanup; exit 130' HUP INT TERM PIPE
touch_hit() { [ -s "$TFILE" ] && grep -qE 'ABS_MT|BTN_TOUCH' "$TFILE" 2>/dev/null; }
if command -v getevent >/dev/null 2>&1; then
  timeout 12 getevent -l </dev/null >"$TFILE" 2>/dev/null & TPID=$!
  echo "$TPID" > "$PFILE"
fi`, helperDir, helperDir, extraFiles)
}

func openCheckShell(sp actionSpec) string {
	if !sp.isOpen {
		return ""
	}
	return fmt.Sprintf(`pm path %s >/dev/null 2>&1 || { echo "IPO_PRE:no_such_app"; exit 0; }`, shQuoteSingle(sp.cmd.pkg))
}

func helperActionShell(hash16, fullHash string, sp actionSpec) string {
	dest := helperDir + "/" + helperPrefix + hash16
	needPre := sp.checkScreen && sp.expectW > 0 && sp.expectH > 0
	preStart, preWait, preChecks := "", "", ""
	if needPre {
		flags := fmt.Sprintf("-w 1080 -q 80 -expect-w %d -expect-h %d", sp.expectW, sp.expectH)
		if !sp.force && sp.patchHex != "" && !sp.patchRect.Empty() {
			flags += fmt.Sprintf(" -check-patch %s -px %d -py %d -pw %d -ph %d", sp.patchHex, sp.patchRect.Min.X, sp.patchRect.Min.Y, sp.patchRect.Dx(), sp.patchRect.Dy())
		}
		preStart = fmt.Sprintf(`"$H" %s > "$CFILE" 2>"$EFILE" & CPID=$!`, flags)
		preWait = `wait "$CPID"; CRC=$?`
	}
	if sp.checkScreen {
		// Emit $ST alongside the fresh image so the next tap updates focusWin/frontPkg (even when empty).
		preChecks += "\n" + `emit_mis() { echo "IPO_PRE_MISMATCH:$1"; [ -n "$ST" ] && printf '%s\n' "$ST"; echo IPO_MISMATCH_IMG; if [ -s "$CFILE" ] && grep -q '^IPO_CHECK_MISMATCH:' "$CFILE"; then tail -n +2 "$CFILE"; else "$H" -w 1080 -q 80 2>/dev/null; fi; exit 0; }`
		if needPre {
			preChecks += "\n" + `CHKHDR=$(head -n 1 "$CFILE" 2>/dev/null)
if [ "$CHKHDR" != "IPO_CHECK_MISMATCH:orient" ] && [ "$CHKHDR" != "IPO_CHECK_MISMATCH:patch" ]; then
  if [ "$CRC" -ne 0 ] || [ "$CHKHDR" != "IPO_CHECK_OK" ]; then
    CERR=$(cat "$EFILE" 2>/dev/null)
    case "$CRC:$CERR" in 126:*|*"Permission denied"*|*"Operation not permitted"*|*"not executable"*|*"cannot execute"*) echo IPO_PRE_HELPER_DENIED ;; *) echo IPO_PRE_CHECK_FAIL ;; esac
    exit 0
  fi
fi`
		}
		if sp.expectPkg != "" {
			preChecks += fmt.Sprintf("\n[ -z \"$CURPKG\" ] && { echo IPO_PRE:check_failed; exit 0; }\n[ \"$CURPKG\" != %s ] && emit_mis \"front_app:$CURPKG\"", shQuoteSingle(sp.expectPkg))
		}
		if needPre {
			preChecks += "\n[ \"$CHKHDR\" = \"IPO_CHECK_MISMATCH:orient\" ] && emit_mis orient"
		}
		if !sp.force && sp.expectWin != "" {
			preChecks += fmt.Sprintf("\n[ -z \"$CURWIN\" ] && { echo IPO_PRE:check_failed; exit 0; }\n[ \"$CURWIN\" != %s ] && emit_mis window", shQuoteSingle(sp.expectWin))
		}
		if !sp.force && sp.patchHex != "" && needPre {
			preChecks += "\n[ \"$CHKHDR\" = \"IPO_CHECK_MISMATCH:patch\" ] && emit_mis patch"
		}
	}
	return fmt.Sprintf(`H=%s
if [ ! -x "$H" ] || [ "$(sha256sum "$H" 2>/dev/null | cut -d' ' -f1)" != "%s" ]; then echo IPO_NEED_HELPER; exit 0; fi
SFILE=%s/.iridium-ipo-st.$$; EFILE=%s/.iridium-ipo-err.$$; CFILE=%s/.iridium-ipo-chk.$$
%s
(
%s
) > "$SFILE" &
SPID=$!; %s
wait "$SPID"; %s
ST=$(cat "$SFILE" 2>/dev/null)
touch_hit && { echo IPO_PRE:human_touch; exit 0; }
CURPKG=$(printf '%%s\n' "$ST" | sed -n 's/^IPO_FRONT_PKG://p' | head -n 1)
CURWIN=$(printf '%%s\n' "$ST" | sed -n 's/^IPO_FOCUS_WIN://p' | head -n 1)
%s%s
%s
touch_hit && { echo IPO_PRE:human_touch; exit 0; }
%s
echo IPO_ACTED
(sleep %s; %s) > "$SFILE" &
PSPID=$!
OUT=$("$H" -w 1080 -q 80 -delay-ms %d -settle -wait-ms 2000 2>"$EFILE"); RC=$?
wait "$PSPID"
PST=$(cat "$SFILE" 2>/dev/null)
touch_hit && echo IPO_TOUCH_AFTER
case "$PST" in *IPO_STATE:screen_off*) echo IPO_POST_STATE:screen_off; exit 0 ;; *IPO_STATE:secure*) echo IPO_POST_STATE:secure; exit 0 ;; esac
if [ "$RC" -ne 0 ]; then
  ERR=$(cat "$EFILE" 2>/dev/null)
  case "$RC:$ERR" in 126:*|*"Permission denied"*|*"Operation not permitted"*|*"not executable"*|*"cannot execute"*) echo IPO_POST_HELPER_DENIED ;; *) echo "IPO_POST_HELPER_FAIL:$RC" ;; esac
  exit 0
fi
[ -n "$PST" ] && echo "$PST"; echo IPO_POST_OK; echo "$OUT"`,
		dest, fullHash, helperDir, helperDir, helperDir,
		touchTrapPrelude(`"$SFILE" "$EFILE" "$CFILE"`),
		screenCheckBody, preStart, preWait,
		stateGateShell(sp, `[ -n "$ST" ] && printf '%s\n' "$ST"; echo IPO_MISMATCH_IMG; "$H" -w 1080 -q 80 2>/dev/null;`),
		preChecks, openCheckShell(sp), sp.actionShell, preWakeSleepOf(sp.delayMs), screenCheckBody, sp.delayMs)
}

func sleepSecOf(delayMs int) string {
	if delayMs <= 600 {
		return "0.6"
	}
	return "1.2"
}

func preWakeSleepOf(delayMs int) string {
	if delayMs <= 600 {
		return "0.2"
	}
	return "0.75"
}

func fallbackActionShell(sp actionSpec) string {
	sleepSec := sleepSecOf(sp.delayMs)
	return fmt.Sprintf(`%s
ST=$(
%s
)
touch_hit && { echo IPO_PRE:human_touch; exit 0; }
%s
%s
touch_hit && { echo IPO_PRE:human_touch; exit 0; }
%s
echo IPO_ACTED
sleep %s
PST=$(
%s
)
touch_hit && echo IPO_TOUCH_AFTER
case "$PST" in *IPO_STATE:screen_off*) echo IPO_POST_STATE:screen_off; exit 0 ;; *IPO_STATE:secure*) echo IPO_POST_STATE:secure; exit 0 ;; esac
[ -n "$PST" ] && echo "$PST"; echo IPO_PNG_START; screencap -p | base64`,
		touchTrapPrelude(""), screenCheckBody, stateGateShell(sp, ""), openCheckShell(sp), sp.actionShell, sleepSec, screenCheckBody)
}

func permilleXY(sfx string, x, y float64) string {
	nx, ny := clampPermille(x), clampPermille(y)
	return fmt.Sprintf(`X%s=$((CW*%d/10000)); Y%s=$((CH*%d/10000)); [ "$X%s" -ge "$CW" ] && X%s=$((CW-1)); [ "$Y%s" -ge "$CH" ] && Y%s=$((CH-1))`, sfx, nx, sfx, ny, sfx, sfx, sfx, sfx)
}

func humanInputShell(in api.PhoneInput) string {
	isNav := in.Kind == "back" || in.Kind == "home" || in.Kind == "recents"
	isWake := in.Kind == "wake"
	skipSize := isNav || isWake
	act := ""
	switch in.Kind {
	case "back":
		act = "input keyevent 4"
	case "home":
		act = "input keyevent 3"
	case "recents":
		act = "input keyevent 187"
	case "wake":
		act = `input keyevent 224; for _i in 1 2 3 4 5 6 7 8 9 10; do case "$(dumpsys power 2>/dev/null | grep -m1 'mWakefulness=')" in *mWakefulness=Awake*) break ;; esac; sleep 0.15; done`
	case "tap":
		act = permilleXY("", in.X, in.Y) + `; input tap "$X" "$Y"`
	case "hold":
		ms := min(5000, max(300, in.DurationMs))
		if in.DurationMs == 0 {
			ms = 600
		}
		act = fmt.Sprintf(`%s; input swipe "$X" "$Y" "$X" "$Y" %d`, permilleXY("", in.X, in.Y), ms)
	case "swipe":
		ms := min(3000, max(100, in.DurationMs))
		if in.DurationMs == 0 {
			ms = 300
		}
		act = fmt.Sprintf(`%s; %s; input swipe "$X1" "$Y1" "$X2" "$Y2" %d`, permilleXY("1", in.X, in.Y), permilleXY("2", in.X2, in.Y2), ms)
	}
	return fmt.Sprintf(`for _pf in %s/.iridium-ipo-gp.*; do [ -f "$_pf" ] || continue; _gp=$(cat "$_pf" 2>/dev/null); [ -n "$_gp" ] && { pkill -P "$_gp" 2>/dev/null; kill "$_gp" 2>/dev/null; }; done
rm -f %s/.iridium-ipo-*
ST=$(
%s
)
%s
if [ "%t" = "false" ]; then
  SZ=$(printf '%%s\n' "$ST" | sed -n 's/^IPO_CUR_SIZE://p' | head -n 1); CW=${SZ%%x*}; CH=${SZ##*x}
  case "$CW:$CH" in *[!0-9:]*|:*|*:) echo IPO_PRE:no_size; exit 0 ;; esac
  [ "$CW" -le 0 ] || [ "$CH" -le 0 ] && { echo IPO_PRE:no_size; exit 0; }
fi
%s
echo IPO_INPUT_OK`, helperDir, helperDir, screenCheckBody, stateGateShell(actionSpec{allowSecure: isNav || isWake, allowOff: isWake, allowLockS: isWake}, ""), skipSize, act)
}

func clampPermille(v float64) int {
	return min(10000, max(0, int(v*10000+0.5)))
}
