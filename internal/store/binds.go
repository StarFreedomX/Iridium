package store

import (
	"cmp"
	"database/sql"
	"slices"
	"sync"

	"github.com/kumoSleeping/iridium/internal/fault"
)

// A login of this node bound to a login of a linked node (docs/link.md "账号绑定"): both kept by
// their whole IDs, so that renaming a node (RenameApp, NodeIDs) renames them too. One row a
// login and peer node: a login binds to at most one login of each node.
const bindsSchema = `CREATE TABLE binds (
 here TEXT NOT NULL,
 peer TEXT NOT NULL,
 there TEXT NOT NULL,
 state TEXT NOT NULL,
 name_node TEXT NOT NULL DEFAULT '',
 face_node TEXT NOT NULL DEFAULT '',
 ask TEXT NOT NULL DEFAULT '',
 at INTEGER NOT NULL,
 PRIMARY KEY (here, peer)
);
CREATE UNIQUE INDEX binds_there ON binds(there);`

// Bind states.
const (
	BindSent  = "sent"  // asked there by the login here
	BindAsked = "asked" // asked here by the login there
	BindBound = "bound"
	// BindDrop: ended here, the other node to be told (as it is next reached); no pair.
	BindDrop = "drop"
)

// Bind is a row of binds (or a derived indirect pair with Via set). Ask: an asked one's request as it came (JSON).
type Bind struct {
	Here, Peer, There, State string
	Via                      string
	NameNode, FaceNode       string
	GitHubNode               string
	Ask                      string
	At, LooksAt              int64
}

// PeerBind is one direct bound pair attested by linked node Peer for its own login Here with There.
type PeerBind struct {
	Peer, Here, There  string
	NameNode, FaceNode string
	GitHubNode         string
	LooksAt            int64
	Name               string
}

// ErrBound: the login here, or the one there, is bound already to another of that node.
var ErrBound = fault.New(fault.Bound, "bound already")

type bindCache struct {
	mu        sync.Mutex
	rows      []Bind
	read      bool
	peers     []PeerBind
	peersRead bool
}

func (s *Store) bindsChanged() {
	s.binds.mu.Lock()
	s.binds.read = false
	s.binds.rows = nil
	s.binds.peersRead = false
	s.binds.peers = nil
	s.binds.mu.Unlock()
}

// Binds is every row, read once till one changes. Callers do not change it.
func (s *Store) Binds() ([]Bind, error) {
	s.binds.mu.Lock()
	defer s.binds.mu.Unlock()
	if s.binds.read {
		return s.binds.rows, nil
	}
	rows, err := s.db.Query(`SELECT here, peer, there, state, name_node, face_node, github_node, ask, at, looks_at FROM binds ORDER BY at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Bind
	for rows.Next() {
		var b Bind
		if err := rows.Scan(&b.Here, &b.Peer, &b.There, &b.State, &b.NameNode, &b.FaceNode, &b.GitHubNode, &b.Ask, &b.At, &b.LooksAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	s.binds.rows, s.binds.read = out, true
	return out, nil
}

// PutBind keeps b in place of what is there for its login here and peer, and of the login
// there. ErrBound where either login is bound to another, or b is a request while they are bound.
func (s *Store) PutBind(b Bind) error {
	defer s.bindsChanged()
	if b.At == 0 {
		b.At = now()
	}
	if b.LooksAt == 0 {
		b.LooksAt = b.At
	}
	return s.Tx(func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT here, there, state FROM binds WHERE (here = ? AND peer = ?) OR there = ?`, b.Here, b.Peer, b.There)
		if err != nil {
			return err
		}
		for rows.Next() {
			var here, there, state string
			if err := rows.Scan(&here, &there, &state); err != nil {
				rows.Close()
				return err
			}
			if state == BindBound && (b.State != BindBound || here != b.Here || there != b.There) {
				rows.Close()
				return ErrBound
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM binds WHERE (here = ? AND peer = ?) OR there = ?`, b.Here, b.Peer, b.There); err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO binds(here, peer, there, state, name_node, face_node, github_node, ask, at, looks_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
			b.Here, b.Peer, b.There, b.State, b.NameNode, b.FaceNode, b.GitHubNode, b.Ask, b.At, b.LooksAt)
		return err
	})
}

// DropBind forgets the row of here and there, whatever its state: whether there was one.
func (s *Store) DropBind(here, there string) (bool, error) {
	defer s.bindsChanged()
	r, err := s.db.Exec(`DELETE FROM binds WHERE here = ? AND there = ?`, here, there)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n > 0, err
}

// EndBind ends the row of here and there, whatever its state: kept as BindDrop till the other
// node is told (DropBind).
func (s *Store) EndBind(here, there string) error {
	defer s.bindsChanged()
	_, err := s.db.Exec(`UPDATE binds SET state = ?, ask = '' WHERE here = ? AND there = ?`, BindDrop, here, there)
	return err
}

// SetBindLooks sets whose name and face a bound pair shows and whose GitHub it acts by: whether
// it is bound.
func (s *Store) SetBindLooks(here, there, nameNode, faceNode, githubNode string, looksAt int64) (bool, error) {
	defer s.bindsChanged()
	if looksAt == 0 {
		looksAt = now()
	}
	r, err := s.db.Exec(`UPDATE binds SET name_node = ?, face_node = ?, github_node = ?, looks_at = ? WHERE here = ? AND there = ? AND state = ?`,
		nameNode, faceNode, githubNode, looksAt, here, there, BindBound)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n > 0, err
}

// SetPersonLooks sets whose name and face every direct bound row of here shows.
func (s *Store) SetPersonLooks(here, nameNode, faceNode string, looksAt int64) (bool, error) {
	defer s.bindsChanged()
	if looksAt == 0 {
		looksAt = now()
	}
	r, err := s.db.Exec(`UPDATE binds SET name_node = ?, face_node = ?, looks_at = ? WHERE here = ? AND state = ?`,
		nameNode, faceNode, looksAt, here, BindBound)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n > 0, err
}

// PeerBinds is every peer-attested bound edge, read once till one changes. Callers do not change it.
func (s *Store) PeerBinds() ([]PeerBind, error) {
	s.binds.mu.Lock()
	defer s.binds.mu.Unlock()
	if s.binds.peersRead {
		return s.binds.peers, nil
	}
	rows, err := s.db.Query(`SELECT peer, here, there, name_node, face_node, github_node, looks_at, name FROM peer_binds ORDER BY peer, here, there`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PeerBind
	for rows.Next() {
		var e PeerBind
		if err := rows.Scan(&e.Peer, &e.Here, &e.There, &e.NameNode, &e.FaceNode, &e.GitHubNode, &e.LooksAt, &e.Name); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	s.binds.peers, s.binds.peersRead = out, true
	return out, nil
}

// PutPeerBinds replaces peer's attested bound edges, returning whether they changed.
func (s *Store) PutPeerBinds(peer string, edges []PeerBind) (bool, error) {
	clean := make([]PeerBind, 0, len(edges))
	for _, e := range edges {
		e.Peer = peer
		clean = append(clean, e)
	}
	slices.SortFunc(clean, func(a, b PeerBind) int {
		return cmp.Or(cmp.Compare(a.Here, b.Here), cmp.Compare(a.There, b.There))
	})
	clean = slices.CompactFunc(clean, func(a, b PeerBind) bool { return a.Here == b.Here && a.There == b.There })

	existing, err := s.PeerBinds()
	if err != nil {
		return false, err
	}
	var was []PeerBind
	for _, e := range existing {
		if e.Peer == peer {
			was = append(was, e)
		}
	}
	if slices.Equal(was, clean) {
		return false, nil
	}
	defer s.bindsChanged()
	err = s.Tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM peer_binds WHERE peer = ?`, peer); err != nil {
			return err
		}
		for _, e := range clean {
			if _, err := tx.Exec(`INSERT INTO peer_binds(peer, here, there, name_node, face_node, github_node, looks_at, name) VALUES(?,?,?,?,?,?,?,?)`,
				e.Peer, e.Here, e.There, e.NameNode, e.FaceNode, e.GitHubNode, e.LooksAt, e.Name); err != nil {
				return err
			}
		}
		return nil
	})
	return err == nil, err
}

// DropPeerBinds forgets all peer-attested edges reported by or naming node.
func (s *Store) DropPeerBinds(node string) (bool, error) {
	if node == "" {
		return false, nil
	}
	defer s.bindsChanged()
	pat := node + "/*"
	r, err := s.db.Exec(`DELETE FROM peer_binds WHERE peer = ? OR here GLOB ? OR there GLOB ?`, node, pat, pat)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n > 0, err
}
