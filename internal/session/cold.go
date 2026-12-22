package session

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"time"

	"github.com/kumoSleeping/iridium/internal/hold"
	"github.com/kumoSleeping/iridium/internal/platform"
	"github.com/kumoSleeping/iridium/internal/storage"
)

const recordIdle = 30 * time.Minute

// trimRecord releases the index, the blocks and the Hub's serialized copy.
// Keep end, tailFrom and said for an unchanged list and a lazy read on reopen.
func (h *Hosted) trimRecord(now time.Time) {
	h.pubMu.Lock()
	defer h.pubMu.Unlock()
	// Draft filters can read session state under the hub lock. Take mu inside
	// the callback in the same order and check again for a concurrent start.
	h.m.o.Hub.EvictUnwatched("session:"+h.id, func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.live || h.starting || h.restarting || !h.caught.Load() || len(h.tasks) > 0 || len(h.asks) > 0 {
			return false
		}
		if h.file == nil || now.Sub(h.recordUsed) < recordIdle {
			return false
		}
		h.file, h.tail = nil, nil
		return true
	}, "context:"+h.id)
}

// trimOutLog cleans stopped, caught-up cold holder files:
//   - Always removes in.log and 0-byte err.log once cold (including own-record agents).
//   - Removes out.log once a verified native transcript exists on disk (even while unarchived, since
//     next spawn deletes out.log anyway). Own-record agents (Agy, OpenCode) keep out.log so
//     cumulative byte-offset deduplication in record.jsonl remains intact.
func (h *Hosted) trimOutLog(now time.Time) {
	hasOut, hasAux, latestMod := inspectColdHoldFiles(h.dir)
	if !hasOut && !hasAux {
		return
	}
	if !h.qmu.TryLock() {
		return
	}
	defer h.qmu.Unlock()
	if !h.startMu.TryLock() {
		return
	}
	defer h.startMu.Unlock()
	h.mu.Lock()
	active := h.live || h.starting || h.restarting || !h.caught.Load() || h.meta.Machine != "" || len(h.queue) != 0 || h.removed.Load()
	cold := (!h.recordUsed.IsZero() && now.Sub(h.recordUsed) >= recordIdle) || (h.recordUsed.IsZero() && now.Sub(latestMod) >= recordIdle)
	agent := h.meta.Agent
	h.mu.Unlock()
	if active || !cold {
		return
	}
	removeOut := false
	if hasOut {
		if path, err := h.findTranscript(); err == nil && storage.Native(agent, h.discoveredAs(), path) {
			removeOut = true
		}
	}
	if !removeOut && !hasAux {
		return
	}
	unlock, ok := tryHoldDirLock(h.dir)
	if !ok {
		return
	}
	defer unlock()
	cleanStoppedHoldFiles(h.dir, removeOut)
}

// TrimColdLogs runs a cold-session memory and holder-log sweep across all stopped local sessions,
// and removes the temporary directories and shell runs left.
func (m *Manager) TrimColdLogs() {
	m.TrimColdLogsAt(time.Now())
}

// TrimColdLogsAt runs TrimColdLogs using the supplied reference timestamp.
func (m *Manager) TrimColdLogsAt(now time.Time) {
	m.mu.Lock()
	hosted := make([]*Hosted, 0, len(m.hosted))
	for _, h := range m.hosted {
		hosted = append(hosted, h)
	}
	m.mu.Unlock()
	for _, h := range hosted {
		if !h.isLive() {
			h.trimRecord(now)
			h.trimOutLog(now)
		}
	}
	m.sweepTmp(now)
	m.sweepShellDirs()
}

// tmpKeep is how long a stopped session's TMPDIR stays: resumed before, its agent finds its files.
const tmpKeep = 3 * 24 * time.Hour

func (m *Manager) tmpRoot() string { return filepath.Join(m.o.Config.StatePath(), "t") }

// tmpName names session id's TMPDIR in tmpRoot. Short: a unix socket's whole path has 104 bytes
// on a Mac (108 on Linux), and programs make theirs under TMPDIR.
func tmpName(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:4])
}

// sweepTmp removes the TMPDIRs of the sessions gone, and of those stopped tmpKeep ago or longer.
func (m *Manager) sweepTmp(now time.Time) {
	ds, err := os.ReadDir(m.tmpRoot())
	if err != nil {
		return
	}
	m.mu.Lock()
	by := make(map[string]*Hosted, len(m.hosted))
	for id, h := range m.hosted {
		by[tmpName(id)] = h
	}
	m.mu.Unlock()
	for _, d := range ds {
		if h := by[d.Name()]; h != nil && !h.dropsTmp(now) {
			continue
		}
		_ = os.RemoveAll(filepath.Join(m.tmpRoot(), d.Name()))
	}
}

// dropsTmp: h's agent ended tmpKeep ago or longer, and none starts now.
func (h *Hosted) dropsTmp(now time.Time) bool {
	h.mu.Lock()
	busy := h.live || h.starting || h.restarting || !h.caught.Load() || len(h.queue) > 0
	h.mu.Unlock()
	st, err := os.Stat(filepath.Join(h.dir, hold.FileExit))
	return !busy && err == nil && now.Sub(st.ModTime()) >= tmpKeep && !hold.Alive(h.dir)
}

// ActiveDirs returns all local session working directories (as worktree discovery seeds) and
// the subset belonging to currently live/starting/queued sessions (as protected active cwds).
func (m *Manager) ActiveDirs() (seeds []string, active []string) {
	m.mu.Lock()
	hosted := make([]*Hosted, 0, len(m.hosted))
	for _, h := range m.hosted {
		hosted = append(hosted, h)
	}
	m.mu.Unlock()
	seenSeed := map[string]bool{}
	seenAct := map[string]bool{}
	for _, h := range hosted {
		h.mu.Lock()
		cwd := h.meta.Cwd
		machine := h.meta.Machine
		live := h.live || h.starting || h.restarting || len(h.queue) > 0
		h.mu.Unlock()
		if machine != "" || cwd == "" {
			continue
		}
		if !seenSeed[cwd] {
			seenSeed[cwd] = true
			seeds = append(seeds, cwd)
		}
		if live && !seenAct[cwd] {
			seenAct[cwd] = true
			active = append(active, cwd)
		}
	}
	return seeds, active
}

func inspectColdHoldFiles(dir string) (hasOut, hasAux bool, latestMod time.Time) {
	note := func(st os.FileInfo) {
		if st.ModTime().After(latestMod) {
			latestMod = st.ModTime()
		}
	}
	if st, err := os.Lstat(filepath.Join(dir, hold.FileOutLog)); err == nil && st.Mode().IsRegular() {
		hasOut = true
		note(st)
	}
	if st, err := os.Lstat(filepath.Join(dir, hold.FileInLog)); err == nil && st.Mode().IsRegular() {
		hasAux = true
		note(st)
	}
	if st, err := os.Lstat(filepath.Join(dir, hold.FileErrLog)); err == nil && st.Mode().IsRegular() && st.Size() == 0 {
		hasAux = true
		note(st)
	}
	if latestMod.IsZero() {
		latestMod = time.Now()
	}
	return hasOut, hasAux, latestMod
}

func cleanStoppedHoldFiles(dir string, removeOut bool) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return
	}
	defer root.Close()
	if removeOut {
		_ = root.Remove(hold.FileOutLog)
	}
	_ = root.Remove(hold.FileInLog)
	if st, err := root.Lstat(hold.FileErrLog); err == nil && st.Mode().IsRegular() && st.Size() == 0 {
		_ = root.Remove(hold.FileErrLog)
	}
}

// tryHoldDirLock acquires the holder directory's lock file if one exists, ensuring no outliving
// holder process is still writing to dir. Returns a no-op unlock and true when no lock file exists.
func tryHoldDirLock(dir string) (func(), bool) {
	lock := filepath.Join(dir, hold.FileLock)
	st, err := os.Lstat(lock)
	if os.IsNotExist(err) {
		return func() {}, true
	}
	if err != nil || !st.Mode().IsRegular() {
		return nil, false
	}
	unlock, err := platform.TryLock(lock)
	if err != nil {
		return nil, false
	}
	return unlock, true
}
