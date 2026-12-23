package bash

import (
	"io/fs"
	"os"
	"path/filepath"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel        = windows.NewLazySystemDLL("kernel32.dll")
	setOutputCP   = kernel.NewProc("SetConsoleOutputCP")
	setInputCP    = kernel.NewProc("SetConsoleCP")
	memoryStatus  = kernel.NewProc("GlobalMemoryStatusEx")
	wideToMulti   = kernel.NewProc("WideCharToMultiByte")
	psapiMemory   = windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo")
	utf8Page      = uintptr(65001)
	systemsOwnCP  = uint32(0) // CP_ACP
	processSelfRW = uint32(windows.PROCESS_QUERY_LIMITED_INFORMATION)
)

// utf8Console has the programs run from here write UTF-8: those of Windows ask their console,
// which is this process's.
func utf8Console() {
	setOutputCP.Call(utf8Page)
	setInputCP.Call(utf8Page)
}

func fromCodePage(b []byte) []byte {
	if len(b) == 0 {
		return b
	}
	n, err := windows.MultiByteToWideChar(systemsOwnCP, 0, &b[0], int32(len(b)), nil, 0)
	if err != nil || n == 0 {
		return b
	}
	u := make([]uint16, n)
	if _, err := windows.MultiByteToWideChar(systemsOwnCP, 0, &b[0], int32(len(b)), &u[0], n); err != nil {
		return b
	}
	return []byte(windows.UTF16ToString(append(u, 0)))
}

func toCodePage(b []byte) []byte {
	u, err := windows.UTF16FromString(string(b))
	if err != nil || len(u) < 2 {
		return b
	}
	in, n := uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1)
	size, _, _ := wideToMulti.Call(0, 0, in, n, 0, 0, 0, 0)
	if size == 0 {
		return b
	}
	out := make([]byte, size)
	wideToMulti.Call(0, 0, in, n, uintptr(unsafe.Pointer(&out[0])), size, 0, 0)
	return out
}

func links(fs.FileInfo) int { return 1 }

// hidden: Windows' own mark, as desktop.ini and ~'s NTUSER.DAT have it.
func hidden(p, _ string) bool {
	n, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return false
	}
	a, err := windows.GetFileAttributes(n)
	return err == nil && a&windows.FILE_ATTRIBUTE_HIDDEN != 0
}

func isCrossDevice(err error) bool {
	le, ok := err.(*os.LinkError)
	return ok && le.Err == windows.ERROR_NOT_SAME_DEVICE
}

func release() string {
	v := windows.RtlGetVersion()
	return itoa(v.MajorVersion) + "." + itoa(v.MinorVersion) + "." + itoa(v.BuildNumber)
}

func itoa(n uint32) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}

func upFor() time.Duration { return windows.DurationSinceBoot() }

func memory() (total, avail uint64) {
	var m struct {
		length, load                       uint32
		total, avail                       uint64
		pageTotal, pageAvail, vTotal, vAvl uint64
		extended                           uint64
	}
	m.length = uint32(unsafe.Sizeof(m))
	memoryStatus.Call(uintptr(unsafe.Pointer(&m)))
	return m.total, m.avail
}

func disk(p string) (total, avail uint64, err error) {
	n, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return 0, 0, err
	}
	var free uint64
	err = windows.GetDiskFreeSpaceEx(n, &avail, &total, &free)
	return total, avail, err
}

func drives() []string {
	bits, _ := windows.GetLogicalDrives()
	var out []string
	for i := range 26 {
		if bits&(1<<i) == 0 {
			continue
		}
		d := string(rune('A'+i)) + ":/"
		if n, _ := windows.UTF16PtrFromString(d); windows.GetDriveType(n) == windows.DRIVE_FIXED {
			out = append(out, d)
		}
	}
	return out
}

func mountOf(p string) string { return filepath.VolumeName(p) + "/" }

func procs() []proc {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	var out []proc
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		p := proc{pid: int(e.ProcessID), ppid: int(e.ParentProcessID), name: windows.UTF16ToString(e.ExeFile[:])}
		p.line = "[" + p.name + "]"
		p.more()
		out = append(out, p)
	}
	return out
}

// more fills in what only the process itself tells, where it may be asked.
func (p *proc) more() {
	h, err := windows.OpenProcess(processSelfRW, false, uint32(p.pid))
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)
	var made, gone, kern, usr windows.Filetime
	if windows.GetProcessTimes(h, &made, &gone, &kern, &usr) == nil {
		p.start = time.Unix(0, made.Nanoseconds())
		p.cpu = time.Duration((uint64(kern.HighDateTime)<<32|uint64(kern.LowDateTime))+(uint64(usr.HighDateTime)<<32|uint64(usr.LowDateTime))) * 100
	}
	var m struct {
		cb, faults             uint32
		peak, set              uintptr
		q1, q2, q3, q4, pf, pp uintptr
	}
	m.cb = uint32(unsafe.Sizeof(m))
	if ok, _, _ := psapiMemory.Call(uintptr(h), uintptr(unsafe.Pointer(&m)), uintptr(m.cb)); ok != 0 {
		p.rss = uint64(m.set)
	}
	b := make([]byte, 4096)
	for range 3 {
		var n uint32
		err := windows.NtQueryInformationProcess(h, windows.ProcessCommandLineInformation, unsafe.Pointer(&b[0]), uint32(len(b)), &n)
		if err == nil {
			if s := (*windows.NTUnicodeString)(unsafe.Pointer(&b[0])).String(); s != "" {
				p.line = s
			}
			return
		}
		if int(n) <= len(b) {
			return
		}
		b = make([]byte, n)
	}
}
