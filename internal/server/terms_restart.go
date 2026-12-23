package server

import (
	"encoding/json"
	"sync"

	"github.com/kumoSleeping/iridium/internal/access"
	"github.com/kumoSleeping/iridium/internal/ident"
	"github.com/kumoSleeping/iridium/internal/term"
)

const (
	restartTermsKey = "terms_restart"
	restartCutOff   = "Iridium restarted while it ran: it was cut off. Check what it did before running it again"
)

// admitAdoptedTerm rebuilds the caller lease and Changed callback for a computer terminal
// restored from a restart snapshot or adopted during executor sync.
func (s *Server) admitAdoptedTerm(termID, computer string, in term.Info) (changed func(), done func(), ok bool) {
	var adoptCaller caller
	hasAdoptCaller := false
	if lc := in.LinkCommand; lc != nil {
		s.seedFarTurn(lc.App, lc.Agent, lc.Holders, lc.HoldersSet)
		adoptCaller = caller{
			Identity:       s.identity(lc.App, lc.Agent, in.By),
			linkFor:        lc.For,
			linkHolders:    lc.Holders,
			linkHoldersSet: lc.HoldersSet,
			hops:           lc.Hops,
			linkCommand:    lc,
		}
		adoptCaller.Limited = in.Limited || lc.Limited
		hasAdoptCaller = true
	} else if in.Opener != "" {
		if node, login, valid := ident.Login(in.Opener); valid {
			adoptCaller = caller{Identity: s.identity(node, login, in.By)}
			adoptCaller.Limited = in.Limited
			hasAdoptCaller = true
		}
	}
	var release func()
	var once sync.Once
	done = func() {
		once.Do(func() {
			if release != nil {
				release()
			}
		})
	}
	if hasAdoptCaller {
		var err error
		release, err = s.admit(adoptCaller, computer, access.NeedBash, func() {
			if cur := s.terms.Get(termID); cur != nil {
				s.terms.Drop(cur.ID)
				cur.Stop()
			}
		})
		if err != nil {
			return nil, nil, false
		}
	}
	changed = func() {
		s.termsChanged()
		cur := s.terms.Get(termID)
		if cur == nil {
			done()
			return
		}
		if ended, _, _ := cur.Ended(); ended {
			done()
		}
	}
	return changed, done, true
}

// saveTerms persists command terminals left running across a server restart.
// Errors are only logged so shutdown and updates are never blocked.
func (s *Server) saveTerms() {
	if s.st == nil || s.terms == nil {
		return
	}
	var snaps []term.Snapshot
	for _, t := range s.terms.List() {
		if snap, ok := t.Snapshot(); ok {
			snaps = append(snaps, snap)
		}
	}
	if len(snaps) == 0 {
		_ = s.st.ForgetKept(restartTermsKey)
		return
	}
	raw, err := json.Marshal(snaps)
	if err != nil {
		s.logf("term: marshaling saved terms: %v", err)
		return
	}
	if err := s.st.Keep(restartTermsKey, string(raw)); err != nil {
		s.logf("term: saving terms for restart: %v", err)
	}
}

// loadTerms restores command terminals saved before the previous shutdown and clears the
// meta entry immediately so stale records cannot replay after a later crash.
func (s *Server) loadTerms() {
	if s.st == nil || s.terms == nil {
		return
	}
	raw := s.st.Kept(restartTermsKey)
	if raw == "" {
		return
	}
	if err := s.st.ForgetKept(restartTermsKey); err != nil {
		s.logf("term: forgetting saved terms: %v", err)
	}
	var snaps []term.Snapshot
	if err := json.Unmarshal([]byte(raw), &snaps); err != nil {
		s.logf("term: reading saved terms: %v", err)
		return
	}
	for _, snap := range snaps {
		in := snap.Info
		if lc := in.LinkCommand; lc != nil {
			s.seedFarTurn(lc.App, lc.Agent, lc.Holders, lc.HoldersSet)
		}
		switch {
		case snap.Exit != nil:
			in.Changed = func() { s.termsChanged() }
			t := s.terms.Add(in, snap.Cols, snap.Rows)
			t.KeepAcrossRestart()
			t.Feed(snap.Base, snap.Raw, true)
			t.EndAt(*snap.Exit, snap.EndAt)
		case in.Computer == "":
			in.Changed = func() { s.termsChanged() }
			t := s.terms.Add(in, snap.Cols, snap.Rows)
			t.KeepAcrossRestart()
			t.Feed(snap.Base, snap.Raw, true)
			t.End(term.Exit{Error: restartCutOff})
		default:
			changed, _, ok := s.admitAdoptedTerm(in.ID, in.Computer, in)
			if !ok {
				continue
			}
			in.Changed = changed
			t := s.terms.Add(in, snap.Cols, snap.Rows)
			t.KeepAcrossRestart()
			t.Pin(snap.Pinned)
			t.Feed(snap.Base, snap.Raw, true)
		}
	}
}
