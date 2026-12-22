package cli

import (
	"strings"
	"testing"

	cu "github.com/kumoSleeping/iridium/icu"
)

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
