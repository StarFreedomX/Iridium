// ipo-helper runs on an Android device via adb shell. It captures the raw screen
// picture, optionally waits until two frames settle, detects UI marks on the
// uncompressed source image, scales down cleanly, and outputs metadata JSON + base64 JPEG.
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"time"

	"github.com/kumoSleeping/iridium/icu/uimark"
	"github.com/kumoSleeping/iridium/internal/ipo/imgutil"
)

type outputMeta struct {
	OrigW    int      `json:"origW"`
	OrigH    int      `json:"origH"`
	OutW     int      `json:"outW"`
	OutH     int      `json:"outH"`
	Captures int      `json:"captures"`
	Settled  bool     `json:"settled"`
	Marks    [][4]int `json:"marks"`
}

func captureRaw() (*image.RGBA, error) {
	var buf bytes.Buffer
	buf.Grow(12 * 1024 * 1024)
	cmd := exec.Command("/system/bin/screencap")
	cmd.Stdout = &buf
	if err := cmd.Run(); err == nil {
		b := buf.Bytes()
		if len(b) >= 16 {
			w := int(binary.LittleEndian.Uint32(b[0:4]))
			h := int(binary.LittleEndian.Uint32(b[4:8]))
			format := binary.LittleEndian.Uint32(b[8:12])
			if w > 0 && h > 0 && w <= 8192 && h <= 8192 && (format == 1 || format == 2) {
				need := w * h * 4
				head := len(b) - need
				if head == 12 || head == 16 {
					px := b[head:]
					if format == 2 {
						// RGBX_8888: ensure alpha channel is opaque for detection/rendering.
						for i := 3; i < len(px); i += 4 {
							px[i] = 255
						}
					}
					return &image.RGBA{Pix: px, Stride: w * 4, Rect: image.Rect(0, 0, w, h)}, nil
				}
			}
		}
	}
	return capturePNG()
}

func capturePNG() (*image.RGBA, error) {
	b, err := exec.Command("/system/bin/screencap", "-p").Output()
	if err != nil {
		return nil, fmt.Errorf("screencap -p: %w", err)
	}
	src, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("decode screencap png: %w", err)
	}
	sb := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, sb.Dx(), sb.Dy()))
	draw.Draw(dst, dst.Bounds(), src, sb.Min, draw.Src)
	return dst, nil
}

func scaleMarks(rects []image.Rectangle, origW, origH, outW, outH int) [][4]int {
	scaled := imgutil.ScaleRects(rects, origW, origH, outW, outH)
	if len(scaled) == 0 {
		return nil
	}
	out := make([][4]int, len(scaled))
	for i, r := range scaled {
		out[i] = [4]int{r.Min.X, r.Min.Y, r.Max.X, r.Max.Y}
	}
	return out
}

func main() {
	width := flag.Int("w", 1080, "max output width")
	q := flag.Int("q", 80, "jpeg quality")
	settle := flag.Bool("settle", false, "wait until two consecutive captures settle")
	waitMs := flag.Int("wait-ms", 2500, "max settle wait in milliseconds")
	skipBlank := flag.Bool("skip-blank", false, "keep waiting while frame is a uniform cold-start splash")
	noMarks := flag.Bool("no-marks", false, "skip UI mark detection")
	delayMs := flag.Int("delay-ms", 0, "sleep before first capture")
	checkHex := flag.String("check-patch", "", "512-char hex 16x16 luma grid")
	px := flag.Int("px", 0, "patch left")
	py := flag.Int("py", 0, "patch top")
	pw := flag.Int("pw", 0, "patch width")
	ph := flag.Int("ph", 0, "patch height")
	expW := flag.Int("expect-w", 0, "expected original width")
	expH := flag.Int("expect-h", 0, "expected original height")
	stream := flag.Bool("stream", false, "stream H.264 screenrecord frames")
	bitrate := flag.Int("bitrate", 4_000_000, "video bitrate for -stream")
	maxSide := flag.Int("max-side", streamMaxW, "max short edge for -stream")
	noSoft := flag.Bool("no-soft", false, "skip software AVC encoder for -stream")
	flag.Parse()
	if *stream {
		runStream(*bitrate, *maxSide, *noSoft)
		return
	}
	if *q < 1 {
		*q = 1
	} else if *q > 100 {
		*q = 100
	}

	if *delayMs > 0 {
		time.Sleep(time.Duration(*delayMs) * time.Millisecond)
	}

	if *checkHex != "" || (*expW > 0 && *expH > 0) {
		img, err := captureRaw()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		origW, origH := img.Rect.Dx(), img.Rect.Dy()
		mismatch := ""
		if *expW > 0 && *expH > 0 && ((origW > origH) != (*expW > *expH) || (origW < origH) != (*expW < *expH)) {
			mismatch = "orient"
		} else if *checkHex != "" {
			rawExp, herr := hex.DecodeString(*checkHex)
			if herr != nil || len(rawExp) != 256 || *pw <= 0 || *ph <= 0 {
				fmt.Fprintln(os.Stderr, "invalid patch check parameters")
				os.Exit(2)
			}
			var exp [256]byte
			copy(exp[:], rawExp)
			outW, outH := origW, origH
			if *width > 0 && origW > *width {
				outW = *width
				outH = max(1, origH*outW/origW)
			}
			sx0, sy0 := (*px)*origW/outW, (*py)*origH/outH
			sx1, sy1 := max(sx0+1, (*px+*pw)*origW/outW), max(sy0+1, (*py+*ph)*origH/outH)
			cur, ok := imgutil.TargetPatchAt(img, image.Rect(sx0, sy0, sx1, sy1))
			if !ok {
				fmt.Fprintln(os.Stderr, "target patch outside captured image")
				os.Exit(2)
			}
			if imgutil.PatchChanged(cur, exp) {
				mismatch = "patch"
			}
		}
		if mismatch == "" {
			fmt.Println("IPO_CHECK_OK")
			return
		}
		fmt.Println("IPO_CHECK_MISMATCH:" + mismatch)
		var rawMarks []image.Rectangle
		if !*noMarks {
			rawMarks = uimark.Detect(img, 100000)
		}
		outImg := imgutil.ShrinkRGBA(img, *width)
		outW, outH := outImg.Rect.Dx(), outImg.Rect.Dy()
		scaled := imgutil.ScaleRects(rawMarks, origW, origH, outW, outH)
		markBoxes := make([][4]int, 0, len(scaled))
		for _, m := range scaled {
			markBoxes = append(markBoxes, [4]int{m.Min.X, m.Min.Y, m.Max.X, m.Max.Y})
		}
		var jpegBuf bytes.Buffer
		if err := jpeg.Encode(&jpegBuf, outImg, &jpeg.Options{Quality: *q}); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		metaLine, _ := json.Marshal(outputMeta{OrigW: origW, OrigH: origH, OutW: outW, OutH: outH, Captures: 1, Settled: true, Marks: markBoxes})
		fmt.Println(string(metaLine))
		fmt.Println(base64.StdEncoding.EncodeToString(jpegBuf.Bytes()))
		return
	}

	img, err := captureRaw()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	captures := 1
	settled := true
	if *settle {
		budget := *waitMs
		if budget <= 0 {
			budget = 2500
		}
		deadline := time.Now().Add(time.Duration(budget) * time.Millisecond)
		settled = false
		for {
			stepStart := time.Now()
			next, err := captureRaw()
			if err != nil {
				break
			}
			captures++
			if imgutil.FramesAlike(img, next) && (!*skipBlank || !imgutil.IsBlankFrame(next)) {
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
				time.Sleep(rem)
			}
		}
	}

	origW, origH := img.Rect.Dx(), img.Rect.Dy()
	var rawMarks []image.Rectangle
	if !*noMarks {
		rawMarks = uimark.Detect(img, 100000)
	}
	outImg := imgutil.ShrinkRGBA(img, *width)
	outW, outH := outImg.Rect.Dx(), outImg.Rect.Dy()

	var jpegBuf bytes.Buffer
	if err := jpeg.Encode(&jpegBuf, outImg, &jpeg.Options{Quality: *q}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	meta := outputMeta{
		OrigW:    origW,
		OrigH:    origH,
		OutW:     outW,
		OutH:     outH,
		Captures: captures,
		Settled:  settled,
		Marks:    scaleMarks(rawMarks, origW, origH, outW, outH),
	}
	metaLine, err := json.Marshal(meta)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(string(metaLine))
	fmt.Println(base64.StdEncoding.EncodeToString(jpegBuf.Bytes()))
}
