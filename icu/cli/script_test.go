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
