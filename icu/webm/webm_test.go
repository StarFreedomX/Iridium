package webm

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/image/vp8"
)

// scene is a window with a list, a photograph and something that moves with i.
func scene(w, h, i int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fill := func(r image.Rectangle, c color.RGBA) { draw.Draw(img, r, image.NewUniform(c), image.Point{}, draw.Src) }
	fill(img.Rect, color.RGBA{245, 245, 247, 255})
	fill(image.Rect(0, 0, w/4, h), color.RGBA{40, 60, 120, 255})
	rng := rand.New(rand.NewPCG(7, 7))
	for y := 20; y < h-20; y += 18 {
		for x := w/4 + 16; x < w/2; x += 7 {
			fill(image.Rect(x, y, x+rng.IntN(5)+1, y+rng.IntN(9)+2), color.RGBA{20, 20, 20, 255})
		}
	}
	for y := h / 2; y < h; y++ {
		for x := w / 2; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(128 + 100*math.Sin(float64(x)/17)), uint8(128 + 90*math.Cos(float64(y)/23)), uint8((x * y) >> 6), 255})
		}
	}
	fill(image.Rect(0, 0, 40, 40).Add(image.Pt(30+i*9%(w-80), 30+i*5%(h-80))), color.RGBA{230, 60, 40, 255})
	return img
}

// mse is the mean squared error of the brightness.
func mse(a, b []uint8, w, h, as, bs int) float64 {
	sum := 0.0
	for y := range h {
		for x := range w {
			d := float64(a[y*as+x]) - float64(b[y*bs+x])
			sum += d * d
		}
	}
	return sum / float64(w*h)
}

// A key frame decodes to exactly what the encoder thinks a player has.
func TestKeyFrame(t *testing.T) {
	for _, size := range []image.Point{{X: 320, Y: 200}, {X: 333, Y: 171}, {X: 16, Y: 16}, {X: 5, Y: 3}} {
		for _, q := range []int{0, 20, 60, 127} {
			e := newEncoder(size.X, size.Y)
			img := image.NewRGBA(image.Rectangle{Max: size})
			draw.Draw(img, img.Rect, scene(320, 200, 3), image.Point{}, draw.Src)
			frame, key, _ := e.encode(img, q, false)
			if !key {
				t.Fatal("the first is no key frame")
			}
			d := vp8.NewDecoder()
			d.Init(bytes.NewReader(frame), len(frame))
			if h, err := d.DecodeFrameHeader(); err != nil || h.Width != size.X || h.Height != size.Y {
				t.Fatal(h, err)
			}
			got, err := d.DecodeFrame()
			if err != nil {
				t.Fatal(size, q, err)
			}
			if m := mse(got.Y, e.rec.y, size.X, size.Y, got.YStride, 16*e.mw); m != 0 {
				t.Errorf("%v at %d: a player's picture differs by %f", size, q, m)
			}
			if m := mse(got.Y, e.src.y, size.X, size.Y, got.YStride, 16*e.mw); q <= 20 && m > 25 {
				t.Errorf("%v at %d: %f from the picture", size, q, m)
			}
		}
	}
}

// ffmpeg plays the whole file to the pictures put in: what a frame leaves "as before" does not drift.
func TestVideo(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg")
	}
	const w, h, n = 322, 214, 60
	v := NewWriter(w, h)
	first := v.Add(scene(w, h, 0), 0, 20)
	if v.Add(scene(w, h, 0), 100*time.Millisecond, 20) != 0 {
		t.Error("the same picture took room")
	}
	for i := 1; i < n; i++ {
		if got := v.Add(scene(w, h, i), time.Duration(i)*400*time.Millisecond, 20); i < 20 && got*4 > first {
			t.Errorf("frame %d takes %d, the first %d", i, got, first)
		}
	}
	file := filepath.Join(t.TempDir(), "v.webm")
	if err := os.WriteFile(file, v.Bytes(n*400*time.Millisecond), 0o600); err != nil {
		t.Fatal(err)
	}
	if to := os.Getenv("WEBM_OUT"); to != "" {
		os.WriteFile(to, v.Bytes(n*400*time.Millisecond), 0o600)
	}
	var complaints bytes.Buffer
	cmd := exec.Command(ffmpeg, "-v", "warning", "-i", file, "-fps_mode", "passthrough", "-f", "rawvideo", "-pix_fmt", "yuv420p", "-")
	cmd.Stderr = &complaints
	out, err := cmd.Output()
	if err != nil || complaints.Len() > 0 {
		t.Fatalf("%v %s", err, complaints.String())
	}
	frame := w*h + 2*((w+1)/2)*((h+1)/2)
	if len(out) != n*frame {
		t.Fatalf("%d frames, want %d", len(out)/frame, n)
	}
	e := newEncoder(w, h)
	for i := range n {
		want := e.plane()
		e.convert(scene(w, h, i), want)
		if m := mse(out[i*frame:], want.y, w, h, w, 16*e.mw); m > 25 {
			t.Fatalf("frame %d is %f from its picture", i, m)
		}
	}
}

func BenchmarkFrame(b *testing.B) {
	img := scene(1280, 800, 1)
	for b.Loop() {
		newEncoder(1280, 800).encode(img, 24, false)
	}
}

// TestInterMotionBitExactFFmpeg checks byte-for-byte agreement between the encoder's
// double-buffered reconstruction and ffmpeg (ffvp8) across fractional vertical and
// horizontal scrolling, stationary sidebars, non-multiple-of-16 dimensions, and a
// sudden scene switch.
func TestInterMotionBitExactFFmpeg(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg")
	}
	for _, sz := range []image.Point{{X: 322, Y: 214}, {X: 640, Y: 400}} {
		w, h := sz.X, sz.Y
		tall := scene(w+200, h+400, 1)
		frameAt := func(i int) *image.RGBA {
			if i == 9 {
				// Sudden scene switch.
				return scene(w, h, 37)
			}
			img := image.NewRGBA(image.Rect(0, 0, w, h))
			// Fractional-ish scroll steps (both vertical and horizontal) with stationary sidebar.
			offY := (i * 23) % 300
			offX := (i * 7) % 120
			if i >= 5 && i < 9 {
				// Reverse direction (negative MV) to catch in-place reference corruption.
				offY = (300 - (i-4)*19) % 300
				offX = (120 - (i-4)*11) % 120
			}
			draw.Draw(img, img.Rect, tall, image.Pt(offX, offY), draw.Src)
			draw.Draw(img, image.Rect(0, 0, w/5, h), tall, image.Pt(0, 0), draw.Src)
			return img
		}

		const n = 12
		enc := newEncoder(w, h)
		var recs []yuv
		var buf []byte
		wb := NewWriter(w, h)
		for i := range n {
			img := frameAt(i)
			f, k, _ := enc.encode(img, 28, i == 0)
			if f == nil {
				t.Fatalf("frame %d unexpectedly skipped", i)
			}
			_ = k
			rCopy := yuv{
				y: append([]uint8(nil), enc.rec.y...),
				u: append([]uint8(nil), enc.rec.u...),
				v: append([]uint8(nil), enc.rec.v...),
			}
			recs = append(recs, rCopy)
			wb.put(f, time.Duration(i)*66*time.Millisecond, k)
		}
		buf = wb.Bytes(n * 66 * time.Millisecond)
		file := filepath.Join(t.TempDir(), "mv.webm")
		if err := os.WriteFile(file, buf, 0o600); err != nil {
			t.Fatal(err)
		}
		var stderr bytes.Buffer
		cmd := exec.Command(ffmpeg, "-v", "error", "-i", file, "-fps_mode", "passthrough", "-f", "rawvideo", "-pix_fmt", "yuv420p", "-")
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil || stderr.Len() > 0 {
			t.Fatalf("%v: ffmpeg err=%v stderr=%s", sz, err, stderr.String())
		}
		uvW, uvH := (w+1)/2, (h+1)/2
		frameBytes := w*h + 2*uvW*uvH
		if len(out) != n*frameBytes {
			t.Fatalf("%v: decoded %d bytes, want %d", sz, len(out), n*frameBytes)
		}
		yStride := 16 * enc.mw
		uvStride := 8 * enc.mw
		for i := range n {
			base := out[i*frameBytes:]
			rec := recs[i]
			diffY, diffU, diffV := 0, 0, 0
			for y := range h {
				for x := range w {
					if base[y*w+x] != rec.y[y*yStride+x] {
						diffY++
					}
				}
			}
			uBase := base[w*h:]
			vBase := base[w*h+uvW*uvH:]
			for y := range uvH {
				for x := range uvW {
					if uBase[y*uvW+x] != rec.u[y*uvStride+x] {
						diffU++
					}
					if vBase[y*uvW+x] != rec.v[y*uvStride+x] {
						diffV++
					}
				}
			}
			if diffY != 0 || diffU != 0 || diffV != 0 {
				t.Fatalf("%v frame %d: byte diffs Y=%d U=%d V=%d", sz, i, diffY, diffU, diffV)
			}
		}
	}
}

func syntheticDenseTextFrame(w, h, scrollY int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fill := func(r image.Rectangle, c color.RGBA) { draw.Draw(img, r, image.NewUniform(c), image.Point{}, draw.Src) }
	fill(img.Rect, color.RGBA{255, 255, 255, 255})
	fill(image.Rect(0, 0, w, 40), color.RGBA{31, 35, 40, 255})
	rng := rand.New(rand.NewPCG(42, 99))
	for row := 0; row < 120; row++ {
		y := 52 + row*20 - scrollY
		if y < 40 || y >= h-10 {
			continue
		}
		x := 20
		for x < w-28 {
			cw := rng.IntN(4) + 3
			fill(image.Rect(x, y, min(x+cw, w-20), y+10), color.RGBA{28, 32, 36, 255})
			x += cw + rng.IntN(3) + 2
			if rng.IntN(6) == 0 {
				x += 8
			}
		}
	}
	return img
}

func syntheticAltWindow(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Rect, image.NewUniform(color.RGBA{18, 22, 32, 255}), image.Point{}, draw.Src)
	for y := 0; y < h; y += 24 {
		for x := 0; x < w; x += 24 {
			if ((x/24)+(y/24))%2 == 0 {
				c := color.RGBA{uint8(60 + (x*180)/w), uint8(40 + (y*170)/h), 195, 255}
				draw.Draw(img, image.Rect(x+2, y+2, x+20, y+20), image.NewUniform(c), image.Point{}, draw.Src)
			}
		}
	}
	return img
}

func decodeIVFYUV(t *testing.T, w, h int, frames [][]byte) []byte {
	t.Helper()
	var ivf bytes.Buffer
	ivf.WriteString("DKIF")
	ivf.Write([]byte{0, 0, 32, 0, 'V', 'P', '8', '0'})
	p16 := func(v uint16) { ivf.Write([]byte{byte(v), byte(v >> 8)}) }
	p32 := func(v uint32) { ivf.Write([]byte{byte(v), byte(v >> 8), byte(v >> 16), byte(v >> 24)}) }
	p64 := func(v uint64) { p32(uint32(v)); p32(uint32(v >> 32)) }
	p16(uint16(w))
	p16(uint16(h))
	p32(15)
	p32(1)
	p32(uint32(len(frames)))
	p32(0)
	for i, f := range frames {
		p32(uint32(len(f)))
		p64(uint64(i))
		ivf.Write(f)
	}
	p := filepath.Join(t.TempDir(), "s.ivf")
	if err := os.WriteFile(p, ivf.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd := exec.Command("ffmpeg", "-v", "error", "-i", p, "-f", "rawvideo", "-pix_fmt", "yuv420p", "-")
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil || stderr.Len() > 0 {
		t.Fatalf("ffmpeg err=%v stderr=%s", err, stderr.String())
	}
	return out
}

func lumaPSNRLimited(ref *image.RGBA, yPlane []byte, w, h int) float64 {
	var sum float64
	for y := range h {
		for x := range w {
			c := ref.RGBAAt(x, y)
			ry := (16829*int(c.R) + 33039*int(c.G) + 6416*int(c.B) + 1<<15 + 16<<16) >> 16
			d := float64(int(yPlane[y*w+x]) - ry)
			sum += d * d
		}
	}
	mse := sum / float64(w*h)
	if mse == 0 {
		return 99
	}
	return 10 * math.Log10(255*255/mse)
}

func TestSharpRefreshAndFFmpegExact(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	const w, h = 1280, 800
	le := NewLiveEncoder(w, h)
	var frames [][]byte
	var recs []yuv
	cloneRec := func() yuv {
		return yuv{bytes.Clone(le.enc.rec.y), bytes.Clone(le.enc.rec.u), bytes.Clone(le.enc.rec.v)}
	}

	var last *image.RGBA
	for i := range 8 {
		im := syntheticDenseTextFrame(w, h, i*48)
		f, _, _ := le.Encode(im, 68, false)
		frames = append(frames, bytes.Clone(f))
		recs = append(recs, cloneRec())
		last = im
	}
	if !le.NeedsSharpRefresh(DefaultSharpQ) {
		t.Fatalf("expected NeedsSharpRefresh(DefaultSharpQ=%d) after q=68 scroll", DefaultSharpQ)
	}
	rf, isKey := le.EncodeSharpRefresh(last, DefaultSharpQ)
	if isKey || len(rf) == 0 {
		t.Fatalf("EncodeSharpRefresh: isKey=%v len=%d, want non-empty inter P-frame", isKey, len(rf))
	}
	frames = append(frames, bytes.Clone(rf))
	recs = append(recs, cloneRec())
	if le.NeedsSharpRefresh(DefaultSharpQ) {
		t.Fatalf("expected NeedsSharpRefresh false right after refresh")
	}
	// Trigger a full window-switch auto-keyframe.
	alt := syntheticAltWindow(w, h)
	kf, isKey, _ := le.Encode(alt, 38, false)
	if !isKey || len(kf) == 0 {
		t.Fatalf("window switch: isKey=%v len=%d, want auto keyframe", isKey, len(kf))
	}
	frames = append(frames, bytes.Clone(kf))
	recs = append(recs, cloneRec())

	out := decodeIVFYUV(t, w, h, frames)
	uvW, uvH := w/2, h/2
	fb := w*h + 2*uvW*uvH
	if len(out) != len(frames)*fb {
		t.Fatalf("decoded %d bytes, want %d", len(out), len(frames)*fb)
	}
	ys, uvs := 16*le.enc.mw, 8*le.enc.mw
	for i, rec := range recs {
		base := out[i*fb:]
		for y := range h {
			for x := range w {
				if base[y*w+x] != rec.y[y*ys+x] {
					t.Fatalf("frame %d Y diff at (%d,%d)", i, x, y)
				}
			}
		}
		ub, vb := base[w*h:], base[w*h+uvW*uvH:]
		for y := range uvH {
			for x := range uvW {
				if ub[y*uvW+x] != rec.u[y*uvs+x] || vb[y*uvW+x] != rec.v[y*uvs+x] {
					t.Fatalf("frame %d UV diff at (%d,%d)", i, x, y)
				}
			}
		}
	}

	// Compare sharp-refreshed frame (index len-2) against JPEG Q72 on the exact same frame.
	var jb bytes.Buffer
	if err := jpeg.Encode(&jb, last, &jpeg.Options{Quality: 72}); err != nil {
		t.Fatal(err)
	}
	jd, err := jpeg.Decode(bytes.NewReader(jb.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	jimg := image.NewRGBA(last.Rect)
	draw.Draw(jimg, jimg.Rect, jd, jd.Bounds().Min, draw.Src)
	jY := make([]byte, w*h)
	for y := range h {
		for x := range w {
			c := jimg.RGBAAt(x, y)
			jY[y*w+x] = uint8((16829*int(c.R) + 33039*int(c.G) + 6416*int(c.B) + 1<<15 + 16<<16) >> 16)
		}
	}
	vp8PSNR := lumaPSNRLimited(last, out[(len(frames)-2)*fb:], w, h)
	jpgPSNR := lumaPSNRLimited(last, jY, w, h)
	t.Logf("DefaultSharpQ=%d refresh=%d B Y-PSNR=%.2f dB vs JPEG Q72 (%d B, %.2f dB)",
		DefaultSharpQ, len(rf), vp8PSNR, jb.Len(), jpgPSNR)
	if vp8PSNR < jpgPSNR {
		t.Fatalf("sharp refresh PSNR %.2f dB < JPEG Q72 %.2f dB", vp8PSNR, jpgPSNR)
	}

}

func TestWindowSwitchEmitsKeyframe(t *testing.T) {
	le := NewLiveEncoder(1280, 800)
	a := syntheticDenseTextFrame(1280, 800, 0)
	b := syntheticAltWindow(1280, 800)
	le.Encode(a, 38, true)
	_, isKey, _ := le.Encode(b, 38, false)
	if !isKey {
		t.Fatal("expected full window switch to emit keyframe")
	}
}

func TestRecordWriterSizeAndValid(t *testing.T) {
	const baselineBytes = 194166 // the same 30-frame scene sequence before the encoder searched for motion
	wr := NewWriter(1280, 800)
	for i := range 30 {
		wr.Add(scene(1280, 800, i), time.Duration(i*200)*time.Millisecond, 24)
	}
	data := wr.Bytes(6 * time.Second)
	t.Logf("record30 bytes=%d (before=%d)", len(data), baselineBytes)
	if len(data) > baselineBytes {
		t.Fatalf("record30 grew: %d > %d", len(data), baselineBytes)
	}
	if _, err := exec.LookPath("ffmpeg"); err == nil {
		p := filepath.Join(t.TempDir(), "rec.webm")
		if err := os.WriteFile(p, data, 0644); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("ffmpeg", "-v", "error", "-i", p, "-f", "null", "-").CombinedOutput(); err != nil || len(out) > 0 {
			t.Fatalf("ffmpeg validation failed: err=%v out=%s", err, string(out))
		}
	}
}
