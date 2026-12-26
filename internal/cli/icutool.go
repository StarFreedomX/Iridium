package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/passthrough"
	"github.com/kumoSleeping/iridium/internal/place"
)

func runICUWith(
	req passthrough.Request,
	callCU func(api.CURun) (api.CUResult, error),
) (passthrough.Result, error) {
	comp := normalizeICUComputer(req.Computer)
	script := strings.TrimSpace(req.Script)
	if script == "" {
		return passthrough.Result{}, errors.New("icu: script is empty")
	}

	rep, err := callCU(api.CURun{
		Computer: comp,
		Script:   script,
		Session:  strings.TrimSpace(req.Session),
		NoZones:  req.NoZones,
		Force:    req.Force,
	})
	if err != nil {
		target := comp
		if target == "" {
			target = "local"
		}
		return passthrough.Result{}, fmt.Errorf("icu on %s: %w", target, err)
	}
	return formatScreenTurnResult("cu", rep, req.NoImage, "image/webp")
}

func normalizeICUComputer(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if machine, _, ok := place.Split(s); ok {
		return machine
	}
	return s
}
