//go:build !darwin

package desktop

import (
	"github.com/egoist/mygo"

	"github.com/kumoSleeping/iridium/internal/macright"
	"github.com/kumoSleeping/iridium/internal/phone"
)

func consoleRights() []ConsoleRight    { return nil }
func granting() bool                   { return false }
func rightShort(k macright.Key) string { return string(k) }

// giveRight opens the page of the system's settings right k is given on: here notifications alone
// are asked for.
func (u *ui) giveRight(k macright.Key) {
	if k != noticeRight {
		return
	}
	open := phone.NoticeSettings
	if !isPhone {
		open = func() error { return mygo.Shell.OpenExternal(noticePage()) }
	}
	if err := open(); err != nil {
		appLog()("notification settings: %v", err)
	}
}
