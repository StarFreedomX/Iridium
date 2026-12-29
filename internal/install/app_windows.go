package install

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/kumoSleeping/iridium/internal/apppath"
	"github.com/kumoSleeping/iridium/internal/version"
)

const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Iridium`
const innoUninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\{6D3D6F87-4E62-4C34-A2A2-6CF0C7D87E31}_is1`
const managedMarker = ".iridium-setup"

var (
	ownExecutable  = os.Executable
	innoInstallDir = readInnoInstallDir
)

// legacyAppDir is where pre-installer builds kept the program beside its data. New installs use
// their chosen program directory and keep this directory for data only.
func legacyAppDir() (string, error) {
	return apppath.Root()
}

// defaultProgramDir is the per-user program directory used by the built-in installer and as the
// default choice in the Windows setup wizard.
func defaultProgramDir() (string, error) {
	root := os.Getenv("LOCALAPPDATA")
	if !filepath.IsAbs(root) {
		return "", errors.New("LOCALAPPDATA must be an absolute path")
	}
	return filepath.Join(root, "Programs", "Iridium"), nil
}

func readInnoInstallDir() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, innoUninstallKey, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	loc, _, _ := k.GetStringValue("InstallLocation")
	k.Close()
	if loc == "" {
		return ""
	}
	return filepath.Clean(loc)
}

// managedProgramDir locates an existing Inno Setup installation: the running binary's own
// directory, Inno's recorded InstallLocation (including custom paths such as D:\Iridium), or the
// default per-user directory when marked as managed.
func managedProgramDir() string {
	if self, err := ownExecutable(); err == nil && isManaged(filepath.Dir(self)) {
		return filepath.Clean(filepath.Dir(self))
	}
	if loc := innoInstallDir(); loc != "" && isManaged(loc) {
		return filepath.Clean(loc)
	}
	if def, err := defaultProgramDir(); err == nil && isManaged(def) {
		return def
	}
	return ""
}

// HasManagedInstall reports whether an Inno Setup installation is present for this user.
func HasManagedInstall() bool { return managedProgramDir() != "" }

// ProgramDir is the installed program's directory: the managed install if present, else the
// per-user default. Runtime commands use it instead of copying a managed installation elsewhere.
func ProgramDir() string {
	if dir := managedProgramDir(); dir != "" {
		return dir
	}
	dir, _ := defaultProgramDir()
	return dir
}

// ProgramPath is the installed executable used by the desktop runtime, if one exists.
func ProgramPath() string {
	if self, err := ownExecutable(); err == nil && isManaged(filepath.Dir(self)) {
		return self
	}
	if dir := managedProgramDir(); dir != "" {
		if p := filepath.Join(dir, exeName); fileExists(p) {
			return p
		}
	}
	if dir, err := defaultProgramDir(); err == nil {
		if p := filepath.Join(dir, exeName); fileExists(p) {
			return p
		}
	}
	if dir, err := legacyAppDir(); err == nil {
		if p := filepath.Join(dir, exeName); fileExists(p) {
			return p
		}
	}
	return ""
}

// newerProgramPath is only used when the database is newer than this binary.
func newerProgramPath() string {
	if p := ProgramPath(); p != "" {
		return p
	}
	return registryProgramPath()
}

func registryProgramPath() string {
	for _, entry := range []struct {
		root registry.Key
		key  string
	}{
		{registry.CURRENT_USER, innoUninstallKey},
		{registry.LOCAL_MACHINE, innoUninstallKey},
		{registry.CURRENT_USER, uninstallKey},
	} {
		k, err := registry.OpenKey(entry.root, entry.key, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		loc, _, _ := k.GetStringValue("InstallLocation")
		k.Close()
		if loc == "" {
			continue
		}
		if p := filepath.Join(filepath.Clean(loc), exeName); fileExists(p) {
			return p
		}
	}
	return ""
}

func fileExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}

// isManaged says this directory is an Inno Setup installation. Inno owns its shortcuts and
// uninstall registration; Iridium owns PATH and its user data.
func isManaged(dir string) bool {
	fi, err := os.Stat(filepath.Join(dir, managedMarker))
	return err == nil && fi.Mode().IsRegular()
}

// IsManagedDir reports whether dir was installed by the Windows setup wizard.
func IsManagedDir(dir string) bool { return isManaged(dir) }

func startMenuLink() (string, error) {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_Programs, 0)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "Iridium.lnk"), nil
}

func writeInnoDisplayVersion() error {
	if version.Version == "" || version.Version == "dev" {
		return nil
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, innoUninstallKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue("DisplayVersion", version.Version)
}

// PlaceApp is shared by the downloaded desktop program and install --place.
func PlaceApp(launch bool) error {
	self, err := ownExecutable()
	if err != nil {
		return err
	}
	// Running directly from an Inno Setup installation: shortcuts and registry already belong to Inno,
	// except user-created desktop or pinned taskbar shortcuts that still point at the legacy directory.
	if isManaged(filepath.Dir(self)) {
		_ = fixLegacyShortcuts(self)
		_ = retireLegacyExe(self)
		return nil
	}
	dbSchema, ownSchema, newer := CheckDatabase("")
	if newer {
		installedPath := newerProgramPath()
		samePath := func(a, b string) bool {
			return same(a, b) || strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
		}
		switch DecidePlaceApp(dbSchema, ownSchema, launch, self, installedPath, samePath) {
		case PlaceLaunchInstalled:
			cmd := exec.Command(installedPath, os.Args[1:]...)
			cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
			if err := cmd.Start(); err != nil {
				return err
			}
			os.Exit(0)
		case PlaceKeepSelf:
			return nil
		case PlaceRefuseNewer:
			return NewerDatabaseError(dbSchema, ownSchema, false)
		}
	}
	// When an Inno Setup installation exists (default or custom directory), update its binary in
	// place and refresh Inno's DisplayVersion instead of refusing or creating a second installation.
	if managed := managedProgramDir(); managed != "" {
		dst, err := Place(self, managed, managed)
		if err != nil {
			return err
		}
		if err := moveTask("iridium", dst); err != nil {
			return err
		}
		_ = fixLegacyShortcuts(dst)
		_ = retireLegacyExe(dst)
		_ = writeInnoDisplayVersion()
		if launch && !strings.EqualFold(filepath.Clean(self), dst) {
			cmd := exec.Command(dst, os.Args[1:]...)
			cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
			if err := cmd.Start(); err != nil {
				return err
			}
			os.Exit(0)
		}
		return nil
	}
	prefix, err := defaultProgramDir()
	if err != nil {
		return err
	}
	lnk, err := startMenuLink()
	if err != nil {
		return err
	}
	installed := strings.EqualFold(filepath.Clean(self), filepath.Join(prefix, exeName))
	if launch && installed && appCurrent(prefix, lnk) {
		return nil
	}
	dst, err := Place(self, prefix, prefix)
	if err != nil {
		return err
	}
	if err := moveTask("iridium", dst); err != nil {
		return err
	}
	if err := registerApp(dst, lnk); err != nil {
		return err
	}
	_ = fixLegacyShortcuts(dst)
	_ = retireLegacyExe(dst)
	if launch && !installed {
		cmd := exec.Command(dst, os.Args[1:]...)
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
		if err := cmd.Start(); err != nil {
			return err
		}
		os.Exit(0)
	}
	return nil
}

// appCurrent avoids repeating shell registration and starting schtasks on normal launches.
func appCurrent(prefix, lnk string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue("DisplayVersion")
	if err != nil || v != version.Version {
		return false
	}
	for _, file := range []string{lnk, filepath.Join(prefix, "ir.cmd")} {
		if st, err := os.Stat(file); err != nil || !st.Mode().IsRegular() {
			return false
		}
	}
	return true
}

// registerApp refreshes the built-in installer's shortcuts and Installed apps entry.
func registerApp(dst, lnk string) error {
	if err := shortcut(lnk, dst); err != nil {
		return err
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	uninstall := `"` + dst + `" uninstall --app`
	size := uint32(0)
	if fi, err := os.Stat(dst); err == nil && fi.Size() > 0 {
		size = uint32(max(int64(1), fi.Size()>>10))
	}
	for key, value := range map[string]string{
		"DisplayName": "Iridium", "Publisher": "Iridium", "InstallLocation": filepath.Dir(dst),
		"DisplayIcon": dst + ",0", "UninstallString": uninstall, "QuietUninstallString": uninstall + " --quiet",
		"URLInfoAbout":  "https://github.com/kumoSleeping/Iridium",
		"URLUpdateInfo": "https://github.com/kumoSleeping/Iridium/releases",
		"InstallDate":   time.Now().Format("20060102"),
	} {
		if err := k.SetStringValue(key, value); err != nil {
			return err
		}
	}
	if err := k.SetDWordValue("EstimatedSize", size); err != nil {
		return err
	}
	for _, key := range []string{"NoModify", "NoRepair"} {
		if err := k.SetDWordValue(key, 1); err != nil {
			return err
		}
	}
	if version.Version != "dev" {
		return k.SetStringValue("DisplayVersion", version.Version)
	}
	return nil
}

// CompleteManagedSetup is called by the Windows setup after it copied the program. It creates
// the ir.cmd alias and adds the program directory to the current user's PATH.
func CompleteManagedSetup(prefix string) error {
	prefix = filepath.Clean(prefix)
	self, err := ownExecutable()
	if err != nil {
		return err
	}
	dst := filepath.Join(prefix, exeName)
	if !isManaged(prefix) || !strings.EqualFold(filepath.Clean(self), dst) {
		return fmt.Errorf("not the managed Iridium installation at %s", prefix)
	}
	// Upgrade the path in an existing logon task without ending its processes. An old holder keeps
	// running the old renamed image; the next runtime start uses the installed binary.
	if err := moveTask("iridium", dst); err != nil {
		return err
	}
	_ = fixLegacyShortcuts(dst)
	_ = retireLegacyExe(dst)
	return link(dst, prefix)
}

func legacyShortcutDirs() []string {
	var dirs []string
	if desktop, err := windows.KnownFolderPath(windows.FOLDERID_Desktop, 0); err == nil && desktop != "" {
		dirs = append(dirs, desktop)
	}
	if roaming := os.Getenv("APPDATA"); filepath.IsAbs(roaming) {
		dirs = append(dirs, filepath.Join(roaming, "Microsoft", "Internet Explorer", "Quick Launch", "User Pinned", "TaskBar"))
	}
	return dirs
}

func fixLegacyShortcuts(dst string) error {
	legacy, err := legacyAppDir()
	if err != nil {
		return nil
	}
	legacyExe := filepath.Join(legacy, exeName)
	return retargetLegacyLinks(legacyShortcutDirs(), legacyExe, dst, readShortcutTarget, func(file, to string) error {
		return retargetShortcut(file, legacyExe, to)
	})
}

func retireLegacyExe(dst string) error {
	legacy, err := legacyAppDir()
	if err != nil {
		return nil
	}
	return retireLegacyBinary(
		filepath.Join(legacy, exeName),
		dst,
		func() bool { return HasService("iridium") },
		func(to string) error { return moveTask("iridium", to) },
		func() (string, error) {
			_, current, err := appTask("iridium")
			return current, err
		},
		func(dir string) {
			_ = os.Remove(filepath.Join(dir, "ir.cmd"))
			_ = userPath(dir, false)
		},
	)
}

// runTask calls Task Scheduler without a console even after the GUI detached.
func runTask(args ...string) ([]byte, error) {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "schtasks.exe"), args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	return cmd.Output()
}

// appTask reads the registered action, not just the copy kept by the installer.
// A task of the same name created by a different program is left alone.
func appTask(unit string) ([]byte, string, error) {
	raw, err := runTask("/Query", "/TN", unit, "/XML")
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return nil, "", nil
		}
		return nil, "", err
	}
	text := fromUTF16(raw)
	argv := argvOf("windows", text)
	if len(argv) < 2 || (argv[1] != "run" && argv[1] != "serve") || !bytes.Contains(text, []byte("Iridium (written by iridium install)")) {
		return nil, "", nil
	}
	return text, argv[0], nil
}

// moveTask changes only the executable in an existing Iridium logon task.
// Preserve its arguments, account, triggers and currently running process.
func moveTask(unit, dst string) error {
	raw, current, err := appTask(unit)
	if err != nil || current == "" || strings.EqualFold(current, dst) {
		return err
	}
	file := unitFile(unit)
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		return err
	}
	var path bytes.Buffer
	if err := xml.EscapeText(&path, []byte(dst)); err != nil {
		return err
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	before, rest, ok := strings.Cut(text, "<Command>")
	_, after, end := strings.Cut(rest, "</Command>")
	if !ok || !end {
		return fmt.Errorf("invalid task: %s", file)
	}
	text = before + "<Command>" + path.String() + "</Command>" + after
	text = strings.Replace(text, `encoding="UTF-8"`, `encoding="UTF-16"`, 1)
	tmp, err := os.CreateTemp(filepath.Dir(file), "task-*.xml")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(utf16File(text))
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if _, err = runTask("/Create", "/TN", unit, "/XML", tmp.Name(), "/F"); err != nil {
		return fmt.Errorf("update task %s: %w", unit, err)
	}
	return os.Rename(tmp.Name(), file)
}
