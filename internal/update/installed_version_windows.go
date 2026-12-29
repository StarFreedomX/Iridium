//go:build windows

package update

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

// innoUninstallKey is the per-AppId key Inno Setup writes. Its DisplayVersion is what Windows
// Settings › Apps shows; replacing iridium.exe does not update it by itself.
const innoUninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\{6D3D6F87-4E62-4C34-A2A2-6CF0C7D87E31}_is1`

var openInnoUninstallKey = func() (registry.Key, error) {
	return registry.OpenKey(registry.CURRENT_USER, innoUninstallKey, registry.SET_VALUE)
}

// writeInstalledVersion refreshes DisplayVersion after an in-app update or rollback.
// Installations not managed by Inno keep their existing legacy behavior.
func writeInstalledVersion(exe, version string) error {
	if version == "" {
		return nil
	}
	fi, err := os.Stat(filepath.Join(filepath.Dir(exe), ".iridium-setup"))
	if err != nil || !fi.Mode().IsRegular() {
		return nil
	}
	k, err := openInnoUninstallKey()
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return fmt.Errorf("installed-apps entry for Iridium was not found")
		}
		return err
	}
	defer k.Close()
	return k.SetStringValue("DisplayVersion", version)
}
