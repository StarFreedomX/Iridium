package cuhost

import "sync"

// powerGuard reference-counts active high-fps preview producers and toggles the
// platform background power-throttling policy only on 0->1 and 1->0 transitions.
// apply runs while holding mu so racing acquire/release pairs stay strictly ordered.
type powerGuard struct {
	mu     sync.Mutex
	active int
	apply  func(on bool)
}

func newPowerGuard(apply func(on bool)) *powerGuard {
	return &powerGuard{apply: apply}
}

func (g *powerGuard) acquire() func() {
	g.mu.Lock()
	g.active++
	if g.active == 1 && g.apply != nil {
		g.apply(true)
	}
	g.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			g.mu.Lock()
			g.active--
			if g.active == 0 && g.apply != nil {
				g.apply(false)
			}
			g.mu.Unlock()
		})
	}
}

var defaultPowerGuard = newPowerGuard(setPlatformHighFPSPower)
