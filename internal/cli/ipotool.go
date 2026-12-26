package cli

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/passthrough"
)

func (e *env) exchangeIPORun(in api.PhoneRun) (out api.CUResult, err error) {
	err = e.do(http.MethodPost, "/v1/internal/phones/run", in, &out)
	return
}

func runIPOWith(
	req passthrough.Request,
	callIPO func(api.PhoneRun) (api.CUResult, error),
) (passthrough.Result, error) {
	phone := strings.TrimSpace(req.Phone)
	if phone == "" {
		return passthrough.Result{}, errors.New("ipo: phone is required (<name>@<node>)")
	}
	script := strings.TrimSpace(req.Script)
	if script == "" {
		return passthrough.Result{}, errors.New("ipo: script is empty")
	}
	wantImg := !req.NoImage
	rep, err := callIPO(api.PhoneRun{
		Phone:   phone,
		Script:  script,
		Image:   &wantImg,
		Session: strings.TrimSpace(req.Session),
		NoZones: req.NoZones,
		Force:   req.Force,
	})
	if err != nil {
		return passthrough.Result{}, fmt.Errorf("ipo on %s: %w", phone, err)
	}
	return formatScreenTurnResult("ipo", rep, req.NoImage, "image/jpeg")
}
