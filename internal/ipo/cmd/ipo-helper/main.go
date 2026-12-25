// ipo-helper runs on an Android device via adb shell. It captures the raw screen
// picture, optionally waits until two frames settle, detects UI marks on the
// uncompressed source image, scales down cleanly, and outputs metadata JSON + base64 JPEG.
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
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
	noMarks := flag.Bool("no-marks", false, "skip UI mark detection")
	flag.Parse()

	if *q < 1 {
		*q = 1
	} else if *q > 100 {
		*q = 100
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
