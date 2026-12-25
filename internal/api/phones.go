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

type Phone struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Machine     string     `json:"machine"`
	MachineName string     `json:"machineName"`
	Serial      string     `json:"serial"`
	Model       string     `json:"model,omitempty"`
	ADB         string     `json:"adb,omitempty"`
	State       PhoneState `json:"state,omitempty"`
	Reason      string     `json:"reason,omitempty"`
	Master      string     `json:"master,omitempty"`
	Use         bool       `json:"use,omitempty"`
	Manage      bool       `json:"manage,omitempty"`
}

type Phones struct {
	Phones []Phone `json:"phones"`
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
