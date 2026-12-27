package api

type PhoneState string

const (
	PhoneReady           PhoneState = "ready"
	PhoneComputerOffline PhoneState = "computer_offline"
	PhoneDisconnected    PhoneState = "disconnected"
	PhoneUnauthorized    PhoneState = "unauthorized"
	PhoneNoShell         PhoneState = "no_shell"
	PhoneNoADB           PhoneState = "no_adb"
	PhoneTooOld          PhoneState = "too_old"
)

// Language-neutral codes for Phone.HelperFallback (translated in web/src/i18n).
const (
	PhoneFallbackNotBuilt       = "not_built"
	PhoneFallbackUnsupportedABI = "unsupported_abi"
	PhoneFallbackNoWriteRoot    = "no_write_root"
	PhoneFallbackExecDenied     = "exec_denied"
	PhoneFallbackDeployFailed   = "deploy_failed"
)

type Phone struct {
	ID               string     `json:"id"`
	Name             string     `json:"name"`
	Host             string     `json:"host,omitempty"`
	Machine          string     `json:"machine"`
	MachineName      string     `json:"machineName"`
	Serial           string     `json:"serial"`
	Model            string     `json:"model,omitempty"`
	ADB              string     `json:"adb,omitempty"`
	State            PhoneState `json:"state,omitempty"`
	Reason           string     `json:"reason,omitempty"`
	Master           string     `json:"master,omitempty"`
	Use              bool       `json:"use,omitempty"`
	Manage           bool       `json:"manage,omitempty"`
	HelperFallback   string     `json:"helperFallback,omitempty"`
	VideoUnavailable bool       `json:"videoUnavailable,omitempty"`
}

type Phones struct {
	Phones   []Phone  `json:"phones"`
	Warnings []string `json:"warnings,omitempty"`
}

type AttachedPhone struct {
	Serial  string     `json:"serial"`
	Model   string     `json:"model,omitempty"`
	State   PhoneState `json:"state"`
	Reason  string     `json:"reason,omitempty"`
	PhoneID string     `json:"phoneId,omitempty"`
}

type AttachedPhones struct {
	State   PhoneState      `json:"state"`
	Devices []AttachedPhone `json:"devices"`
}

type NewPhone struct {
	Machine string `json:"machine"`
	Serial  string `json:"serial"`
	Name    string `json:"name"`
	ADB     string `json:"adb,omitempty"`
}

type PhonePatch struct {
	Name   *string `json:"name,omitempty"`
	Serial *string `json:"serial,omitempty"`
	ADB    *string `json:"adb,omitempty"`
}

type PhoneRun struct {
	Phone   string `json:"phone"`
	Script  string `json:"script"`
	Image   *bool  `json:"image,omitempty"`
	Session string `json:"session,omitempty"`
	NoZones bool   `json:"noZones,omitempty"`
	Force   bool   `json:"force,omitempty"`
	By      *CUBy  `json:"by,omitempty"`
}

type PhoneInput struct {
	Phone      string  `json:"phone"`
	Kind       string  `json:"kind"` // "tap", "hold", "swipe", "back", "home", "recents", "wake"
	X          float64 `json:"x,omitempty"`
	Y          float64 `json:"y,omitempty"`
	X2         float64 `json:"x2,omitempty"`
	Y2         float64 `json:"y2,omitempty"`
	DurationMs int     `json:"durationMs,omitempty"`
}
