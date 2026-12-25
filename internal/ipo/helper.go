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
	uiCmdTimeout         = 8 * time.Second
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
		code, msg := c.ClassifyError(ctx, t, out, err)
		if msg != "" {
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
	ID      string
	Name    string
	Serial  string
	ADBPath string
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

type captureResult struct {
	Img      *image.RGBA
	OrigW    int
	OrigH    int
	OutW     int
	OutH     int
	Captures int
	Settled  bool
	Marks    []image.Rectangle
	Locked   bool
	LockSec  bool
	UsedFB   bool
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
// IPO_LOCKED:1, or nothing when awake/unlocked/unprotected. It uses targeted dumpsys
// subcommands (power wakefulness, windows, policy) and matches only real Window #N block
// headers so property lines never clobber the active block; any visible on-screen window
// carrying FLAG_SECURE triggers SECURE even when unfocused or covered by an overlay.
const screenCheckBody = `
wake=$(dumpsys power 2>/dev/null | grep -m1 'mWakefulness=' | sed 's/.*mWakefulness=//; s/[^A-Za-z].*//')
if [ -n "$wake" ] && [ "$wake" != "Awake" ]; then
  echo "IPO_STATE:screen_off"
  exit 0
fi
wstate=$( { dumpsys window windows 2>/dev/null; printf '\n__IPO_POLICY__\n'; dumpsys window policy 2>/dev/null; } | awk '
  function flush() {
    if (cur != "" && (vis || (!saw_vis && surf)) && sec) any_sec=1
    cur=""; vis=0; saw_vis=0; surf=0; sec=0
  }
  /^__IPO_POLICY__$/ { flush(); inpol=1; next }
  !inpol && /^[[:space:]]*Window #[0-9]+ Window\{/ {
    flush()
    cur=$0
    next
  }
  !inpol && cur != "" && /isOnScreen=|isVisible=/ {
    saw_vis=1
    if ($0 ~ /isOnScreen=true/ || $0 ~ /isVisible=true/) vis=1
  }
  !inpol && cur != "" && /mHasSurface=true/ { surf=1 }
  !inpol && cur != "" && (/fl=.*SECURE/ || /FLAG_SECURE/) { sec=1 }
  inpol && /mShowingLockscreen=true|mDreamingLockscreen=true|isStatusBarKeyguard=true|isKeyguardShowing=true/ { lock=1 }
  inpol && /KeyguardStateMonitor|KeyguardServiceDelegate/ { inkg=1; next }
  inpol && inkg && /^[[:space:]]{0,4}[^[:space:]]/ { inkg=0 }
  inpol && inkg && /showing=true/ { lock=1 }
  inpol && inkg && /secure=true/ { lsec=1 }
  END {
    flush()
    if (any_sec) print "SECURE"
    else if (lock) print (lsec ? "LOCKSEC" : "LOCK")
    else print "OK"
  }
')
case "$wstate" in
  SECURE) echo "IPO_STATE:secure" ;;
  LOCKSEC) echo "IPO_LOCKED:secure" ;;
  LOCK) echo "IPO_LOCKED:1" ;;
esac
`

// screenCheckShell aborts the caller shell immediately on screen_off or secure.
const screenCheckShell = `
_ipo_st=$(
` + screenCheckBody + `
)
case "$_ipo_st" in
  IPO_STATE:screen_off|IPO_STATE:secure) echo "$_ipo_st"; exit 0 ;;
  IPO_LOCKED:*) echo "$_ipo_st" ;;
esac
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
  SFILE=%s/.iridium-ipo-st.$$
  EFILE=%s/.iridium-ipo-err.$$
  trap 'rm -f "$SFILE" "$EFILE"' EXIT
  (
%s
  ) > "$SFILE" &
  SPID=$!
  OUT=$("$H" %s 2>"$EFILE"); RC=$?
  wait "$SPID"
  ST=$(cat "$SFILE" 2>/dev/null)
  ERR=$(cat "$EFILE" 2>/dev/null)
  rm -f "$SFILE" "$EFILE"
  case "$ST" in
    IPO_STATE:screen_off|IPO_STATE:secure)
      echo "$ST"
      exit 0
      ;;
  esac
  if [ "$RC" -ne 0 ]; then
    case "$RC:$ERR" in
      126:*|*"Permission denied"*|*"Operation not permitted"*|*"not executable"*|*"cannot execute"*)
        echo "IPO_HELPER_EXEC_DENIED"
        ;;
      *)
        echo "IPO_HELPER_FAIL:$RC"
        ;;
    esac
    exit 1
  fi
  [ -n "$ST" ] && echo "$ST"
  echo "IPO_HELPER_OK"
  echo "$OUT"
  exit 0
fi
`+screenCheckShell+`
echo "IPO_NEED_HELPER"
`, dest, fullHash, helperDir, helperDir, screenCheckBody, flags)
}

func parseScreenPrefix(out string) (rest string, locked, lockSec bool, stateErr *ScreenStateError) {
	lines := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	i := 0
	for ; i < len(lines); i++ {
		l := strings.TrimSpace(lines[i])
		if l == "" {
			continue
		}
		if l == "IPO_STATE:screen_off" {
			return "", false, false, &ScreenStateError{
				State:   "screen_off",
				Message: "手机屏幕已关闭（当前仅查看，不会点亮屏幕）",
				Clear:   true,
			}
		}
		if l == "IPO_STATE:secure" {
			return "", false, false, &ScreenStateError{
				State:   "secure",
				Message: "当前页面禁止截图（FLAG_SECURE）",
				Clear:   true,
			}
		}
		if l == "IPO_LOCKED:secure" {
			locked, lockSec = true, true
			continue
		}
		if l == "IPO_LOCKED:1" {
			locked = true
			continue
		}
		break
	}
	return strings.Join(lines[i:], "\n"), locked, lockSec, nil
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
	b64 := strings.Join(lines[1:], "")
	b64 = strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			return -1
		}
		return r
	}, b64)
	jpegBytes, err := base64.StdEncoding.DecodeString(b64)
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
	return &captureResult{
		Img:      rgba,
		OrigW:    meta.OrigW,
		OrigH:    meta.OrigH,
		OutW:     rgba.Rect.Dx(),
		OutH:     rgba.Rect.Dy(),
		Captures: meta.Captures,
		Settled:  meta.Settled,
		Marks:    marks,
	}, nil
}

func (e *Engine) fallbackFromError(ctx context.Context, t Target, r Runner, width int, settle, noMarks bool, code string, permanent bool) (*captureResult, error) {
	e.setFallback(t.ID, code, permanent)
	return e.captureFallback(ctx, t, r, width, settle, noMarks)
}

func (e *Engine) handleHelperRun(ctx context.Context, t Target, r Runner, out string, runErr error, width int, settle, noMarks, afterDeploy bool) (*captureResult, bool, error) {
	if runErr != nil {
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		rest, locked, lockSec, stateErr := parseScreenPrefix(out)
		if stateErr != nil {
			return nil, false, stateErr
		}
		tr := strings.TrimSpace(rest)
		if strings.HasPrefix(tr, "IPO_HELPER_EXEC_DENIED") {
			res, fbErr := e.fallbackFromError(ctx, t, r, width, settle, noMarks, api.PhoneFallbackExecDenied, true)
			if res != nil && !res.Locked && locked {
				res.Locked, res.LockSec = locked, lockSec
			}
			return res, false, fbErr
		}
		if afterDeploy || strings.HasPrefix(tr, "IPO_HELPER_FAIL:") {
			res, fbErr := e.fallbackFromError(ctx, t, r, width, settle, noMarks, api.PhoneFallbackDeployFailed, false)
			if res != nil && !res.Locked && locked {
				res.Locked, res.LockSec = locked, lockSec
			}
			return res, false, fbErr
		}
		return nil, false, classifyADBError(ctx, t, r, out, runErr)
	}

	rest, locked, lockSec, stateErr := parseScreenPrefix(out)
	if stateErr != nil {
		return nil, false, stateErr
	}
	trimmed := strings.TrimSpace(rest)
	if strings.HasPrefix(trimmed, "IPO_HELPER_OK") {
		payload := strings.TrimPrefix(trimmed, "IPO_HELPER_OK")
		res, err := decodeHelperOutput(payload)
		if err != nil {
			fb, fbErr := e.fallbackFromError(ctx, t, r, width, settle, noMarks, api.PhoneFallbackDeployFailed, false)
			return fb, false, fbErr
		}
		res.Locked, res.LockSec = locked, lockSec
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

func (e *Engine) capture(ctx context.Context, t Target, r Runner, width, quality int, settle, noMarks bool) (*captureResult, error) {
	if err := validateSerial(t.Serial); err != nil {
		return nil, err
	}
	if e.shouldSkipHelper(t.ID, time.Now()) {
		return e.captureFallback(ctx, t, r, width, settle, noMarks)
	}

	arch := e.cachedABI(t.ID)
	var gz []byte
	var fullHash, hash16 string
	var hasAsset bool
	if arch != "" {
		gz, fullHash, hash16, hasAsset = e.embeddedHelper(arch)
	} else {
		_, _, _, hasArm := e.embeddedHelper("arm64")
		_, _, _, hasAmd := e.embeddedHelper("amd64")
		if !hasArm && !hasAmd {
			return e.fallbackFromError(ctx, t, r, width, settle, noMarks, api.PhoneFallbackNotBuilt, true)
		}
		abiCtx, abiCancel := withADBTimeout(ctx, adbCmdTimeout)
		abiOut, err := r.Run(abiCtx, t.ADBPath, "-s", t.Serial, "shell", "getprop ro.product.cpu.abi")
		abiCancel()
		if err != nil {
			return nil, classifyADBError(ctx, t, r, abiOut, err)
		}
		var code string
		arch, code = HelperABI(abiOut)
		if arch == "" {
			return e.fallbackFromError(ctx, t, r, width, settle, noMarks, code, true)
		}
		e.setCachedABI(t.ID, arch)
		gz, fullHash, hash16, hasAsset = e.embeddedHelper(arch)
		if !hasAsset {
			return e.fallbackFromError(ctx, t, r, width, settle, noMarks, api.PhoneFallbackNotBuilt, true)
		}
	}

	runShell := shellCmd(helperRunShell(hash16, fullHash, width, quality, settle, noMarks))
	runCtx, runCancel := withADBTimeout(ctx, adbCmdTimeout)
	out, err := r.Run(runCtx, t.ADBPath, "-s", t.Serial, "shell", runShell)
	runCancel()
	res, needDeploy, err := e.handleHelperRun(ctx, t, r, out, err, width, settle, noMarks, false)
	if !needDeploy {
		return res, err
	}

	if err := deployHelper(ctx, t, r, gz, hash16, fullHash); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		code := api.PhoneFallbackDeployFailed
		permanent := false
		switch {
		case errors.Is(err, ErrNoWriteRoot):
			code = api.PhoneFallbackNoWriteRoot
			permanent = true
		case errors.Is(err, errBadDeployHash):
			permanent = true
		}
		return e.fallbackFromError(ctx, t, r, width, settle, noMarks, code, permanent)
	}

	runCtx2, runCancel2 := withADBTimeout(ctx, adbCmdTimeout)
	out2, err2 := r.Run(runCtx2, t.ADBPath, "-s", t.Serial, "shell", runShell)
	runCancel2()
	res2, _, err2 := e.handleHelperRun(ctx, t, r, out2, err2, width, settle, noMarks, true)
	return res2, err2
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

	script := fmt.Sprintf(`
set -e
TMPGZ=%s
TMPBIN=%s
DEST=%s
trap 'rm -f "$TMPGZ" "$TMPBIN"' EXIT
gzip -dc "$TMPGZ" > "$TMPBIN"
rm -f "$TMPGZ"
SUM=$(sha256sum "$TMPBIN" 2>/dev/null | cut -d' ' -f1)
if [ "$SUM" != "%s" ]; then
  echo "IPO_BAD_HASH:$SUM"
  exit 42
fi
chmod 0755 "$TMPBIN"
mv -f "$TMPBIN" "$DEST"
for f in %s/%s* %s/%s*; do
  [ -e "$f" ] || continue
  [ "$f" = "$DEST" ] && continue
  rm -f "$f"
done
echo "IPO_DEPLOYED"
`, tmpGz, tmpBin, dest, fullHash, helperDir, helperPrefix, helperDir, helperTempPre)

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
	cmd := fmt.Sprintf("rm -f %s/%s* %s/%s* 2>/dev/null || true", helperDir, helperPrefix, helperDir, helperTempPre)
	cctx, cancel := withADBTimeout(ctx, 5*time.Second)
	defer cancel()
	_, _ = r.Run(cctx, t.ADBPath, "-s", t.Serial, "shell", shellCmd(cmd))
}

func (e *Engine) captureFallback(ctx context.Context, t Target, r Runner, width int, settle, noMarks bool) (*captureResult, error) {
	img, locked, lockSec, err := capturePNGViaShell(ctx, t, r)
	if err != nil {
		return nil, err
	}
	captures := 1
	settled := true
	if settle {
		deadline := time.Now().Add(2500 * time.Millisecond)
		settled = false
		for {
			stepStart := time.Now()
			next, l2, ls2, err2 := capturePNGViaShell(ctx, t, r)
			if err2 != nil {
				var se *ScreenStateError
				if errors.As(err2, &se) {
					return nil, err2
				}
				break
			}
			locked, lockSec = l2, ls2
			captures++
			if imgutil.FramesAlike(img, next) {
				img = next
				settled = true
				break
			}
			img = next
			if time.Now().After(deadline) {
				break
			}
			if rem := 150*time.Millisecond - time.Since(stepStart); rem > 0 {
				left := time.Until(deadline)
				if left <= 0 {
					break
				}
				if rem > left {
					rem = left
				}
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(rem):
				}
			}
		}
	}
	origW, origH := img.Rect.Dx(), img.Rect.Dy()
	var rawMarks []image.Rectangle
	if !noMarks {
		rawMarks = uimark.Detect(img, 100000)
	}
	outImg := imgutil.ShrinkRGBA(img, width)
	outW, outH := outImg.Rect.Dx(), outImg.Rect.Dy()
	return &captureResult{
		Img:      outImg,
		OrigW:    origW,
		OrigH:    origH,
		OutW:     outW,
		OutH:     outH,
		Captures: captures,
		Settled:  settled,
		Marks:    imgutil.ScaleRects(rawMarks, origW, origH, outW, outH),
		Locked:   locked,
		LockSec:  lockSec,
		UsedFB:   true,
	}, nil
}

func capturePNGViaShell(ctx context.Context, t Target, r Runner) (*image.RGBA, bool, bool, error) {
	script := screenCheckShell + `
echo "IPO_PNG_START"
screencap -p | base64
`
	cctx, cancel := withADBTimeout(ctx, adbCmdTimeout)
	out, err := r.Run(cctx, t.ADBPath, "-s", t.Serial, "shell", shellCmd(script))
	cancel()
	if err != nil {
		return nil, false, false, classifyADBError(ctx, t, r, out, err)
	}
	rest, locked, lockSec, stateErr := parseScreenPrefix(out)
	if stateErr != nil {
		return nil, false, false, stateErr
	}
	_, after, ok := strings.Cut(rest, "IPO_PNG_START")
	if !ok {
		return nil, false, false, fmt.Errorf("系统截图输出不完整")
	}
	b64 := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			return -1
		}
		return r
	}, after)
	data, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, false, false, fmt.Errorf("解码系统截图失败: %w", err)
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, false, false, fmt.Errorf("解析系统截图 PNG 失败: %w", err)
	}
	return toRGBA(src), locked, lockSec, nil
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
