package cli

import (
	"context"
	"image"
	"image/color"
	"strings"
	"testing"

	cu "github.com/kumoSleeping/iridium/icu"
)

type stubBackend struct {
	img    image.Image
	drags  int
	downs  int
	ups    int
}

func (s *stubBackend) Permissions() cu.Permissions {
	return cu.Permissions{ScreenRecording: true, Accessibility: true}
}
func (s *stubBackend) Displays() ([]cu.Display, error) {
	b := s.img.Bounds()
	return []cu.Display{{Main: true, LogicalW: float64(b.Dx()), LogicalH: float64(b.Dy()), PixelW: b.Dx(), PixelH: b.Dy(), Scale: 1}}, nil
}
func (s *stubBackend) Capture(context.Context, cu.Display) (image.Image, error) { return s.img, nil }
func (s *stubBackend) Input(cu.Window, *cu.Cursor) (cu.Input, error)            { return s, nil }
func (s *stubBackend) Point(cu.FloatPoint, bool)                                {}
func (s *stubBackend) Done()                                                    {}
func (s *stubBackend) Hold([]cu.Modifier)                                       {}
func (s *stubBackend) Move(cu.FloatPoint) error                                 { return nil }
func (s *stubBackend) DragMove(cu.FloatPoint, cu.Button) error                  { s.drags++; return nil }
func (s *stubBackend) MouseButton(_ cu.FloatPoint, _ cu.Button, down bool, _ int) error {
	if down {
		s.downs++
	} else {
		s.ups++
	}
	return nil
}
func (s *stubBackend) Scroll(cu.FloatPoint, int, int) error     { return nil }
func (s *stubBackend) PinchZoom(cu.FloatPoint, int) error       { return nil }
func (s *stubBackend) TypeText(string, bool) error              { return nil }
func (s *stubBackend) PressKey([]cu.Modifier, cu.KeyCode) error { return nil }

func TestScriptCleanShotAndDraw(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 640, 400))
	for y := 0; y < 400; y++ {
		for x := 0; x < 640; x++ {
			img.SetRGBA(x, y, color.RGBA{240, 240, 240, 255})
		}
	}
	sb := &stubBackend{img: img}
	eng, err := cu.NewEngine(sb, cu.Options{Memory: &cu.MemorySession{}, Format: "png", MaxWidth: 640})
	if err != nil {
		t.Fatal(err)
	}
	script := strings.Join([]string{
		"shot --clean",
		"draw %200,200 %500,300 %800,200 --smooth",
		"draw rect %100,100 %400,400",
		"draw circle %500,500 %650,500",
	}, "\n")
	res, err := RunScript(context.Background(), eng, strings.NewReader(script), false, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.StoppedReason != "" || res.Completed != 4 {
		t.Fatalf("script failed: completed=%d/%d stopped=%q steps=%+v", res.Completed, res.Total, res.StoppedReason, res.Steps)
	}
	if sb.downs != 3 || sb.ups != 3 || sb.drags < 30 {
		t.Fatalf("unexpected draw counts: downs=%d ups=%d drags=%d", sb.downs, sb.ups, sb.drags)
	}
}

func TestOffscreenWindowIsTold(t *testing.T) {
	for _, off := range []bool{false, true} {
		var shot, run strings.Builder
		printPlain(&shot, cu.StepResult{Background: true, Window: &cu.Window{ID: 7, App: "Zen", Offscreen: off}})
		printPlain(&run, RunResult{Steps: []ScriptStepResult{{Line: "click A1", Offscreen: off}}})
		for _, out := range []string{shot.String(), run.String()} {
			if strings.Contains(out, "onscreen=false") != off || strings.Contains(out, offscreenNote) != off {
				t.Errorf("offscreen %v: %s", off, out)
			}
		}
	}
}

func TestCoveredWindowIsTold(t *testing.T) {
	yes, no := true, false
	for _, c := range []struct {
		covered bool
		changed *bool
		note    bool
	}{{false, &no, false}, {true, &yes, false}, {true, &no, true}} {
		var shot, run strings.Builder
		printPlain(&shot, cu.StepResult{Background: true, Changed: c.changed, Window: &cu.Window{ID: 7, App: "Zen", Covered: c.covered}})
		printPlain(&run, RunResult{Steps: []ScriptStepResult{{Line: "click A1", Changed: c.changed, Covered: c.covered}}})
		for _, out := range []string{shot.String(), run.String()} {
			if strings.Contains(out, "covered=true") != c.covered || strings.Contains(out, coveredNote) != c.note {
				t.Errorf("covered %v, changed %v: %s", c.covered, *c.changed, out)
			}
		}
	}
}
