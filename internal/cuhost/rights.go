package cuhost

import (
	"slices"
	"strings"
	"sync"
	"time"

	cu "github.com/kumoSleeping/iridium/icu"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/macright"
)

// askedFor is how long an answer to Ask holds: a live view tries again at every frame.
const askedFor = 20 * time.Second

func init() {
	cu.ScreenGivenSince = func() bool { return macright.Has(macright.Screen) }
}

type asked struct {
	sync.Mutex
	at     time.Time
	rights []macright.Key
	told   bool
}

// reason is msg, the error of a call by makes: failed for a right macOS has not given, it names
// all that are missing, this computer's person asked for them.
func (h *Host) reason(by *api.CUBy, msg string) string {
	if !strings.Contains(msg, cu.NoAccessRight) && !strings.Contains(msg, cu.NoScreenRight) || h.Missing == nil {
		return msg
	}
	miss := h.Missing()
	if len(miss) == 0 {
		return msg
	}
	a := &h.asked
	a.Lock()
	defer a.Unlock()
	if time.Since(a.at) >= askedFor || !slices.Equal(a.rights, miss) {
		a.at, a.rights = time.Now(), miss
		a.told = h.Ask != nil && h.Ask(by, miss)
	}
	return (&macright.Error{Rights: miss, Told: a.told}).Error()
}
