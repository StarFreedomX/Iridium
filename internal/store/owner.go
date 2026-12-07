package store

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"
)

// The host's "local" split by what it meant (docs/node.md "升级", 0.2.115): a person, the
// owner's login; Iridium's own words, "system"; both, where the rows cannot tell, the owner.
// A place keeps none ("" is this node already: channels.machine, usage.machine). What another
// Iridium or a computer said is theirs and stays (inputs.login, "usagename:<app>/local"): read as
// that side's owner (an alias).

// hostID and systemID are the stored IDs (gate.HostID, api.SystemID; not imported: the store is
// below them). noteUser is Iridium's lines' author before 0.2.115 (satori.NoteUser then).
const (
	hostID      = "local"
	systemID    = "system"
	noteUser    = "iridium"
	oldIridium  = "Iridium" // the terminal of Iridium's own lines before 0.2.115 (api.SourceIridium)
	webApp      = "ir_web"
	everyoneRow = "*"
)

// hostMembers are the host as a channel's member, a reader, a favorite's: "local/*" (the host's
// one way, its app's all) and "local/local".
var hostMembers = []string{hostID + "/*", hostID + "/" + hostID}

// MergeReport is what MergeLocal changed, by "table.column (to)", and what it left.
type MergeReport struct {
	Owner   string
	Changed map[string]int64
	// Dropped: host rows whose owner's row was there already, or that the channel's people
	// covered (everyone, all of ir_web) with nothing of their own; by table.
	Dropped map[string]int64
}

// Total is how many rows it changed or dropped.
func (r *MergeReport) Total() int64 {
	var n int64
	for _, v := range r.Changed {
		n += v
	}
	for _, v := range r.Dropped {
		n += v
	}
	return n
}

func (r *MergeReport) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "local split, owner %s:", r.Owner)
	for _, part := range []struct {
		what string
		m    map[string]int64
	}{{"changed", r.Changed}, {"dropped", r.Dropped}} {
		keys := make([]string, 0, len(part.m))
		for k, n := range part.m {
			if n > 0 {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(&b, " %s %s %d;", part.what, k, part.m[k])
		}
	}
	return b.String()
}

// MergeLocal splits the host's "local" in the stored rows (docs/node.md "升级"): the person into
// the owner's login (owner, its ID), Iridium's own words into "system". One transaction; run
// again, it changes nothing. ownerName is the owner's name now, for the rows that keep a name.
func (s *Store) MergeLocal(owner, ownerName string) (*MergeReport, error) {
	if owner == "" || owner == hostID {
		return nil, fmt.Errorf("merge local: no owner")
	}
	rep := &MergeReport{Owner: owner, Changed: map[string]int64{}, Dropped: map[string]int64{}}
	err := s.Tx(func(tx *sql.Tx) error { return mergeLocal(tx, rep, owner, ownerName) })
	if err != nil {
		return nil, err
	}
	return rep, nil
}

func mergeLocal(tx *sql.Tx, rep *MergeReport, owner, ownerName string) error {
	member := webApp + "/" + owner
	exec := func(key string, dropped bool, q string, args ...any) error {
		res, err := tx.Exec(q, args...)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		n, _ := res.RowsAffected()
		if dropped {
			rep.Dropped[key] += n
		} else {
			rep.Changed[key] += n
		}
		return nil
	}
	hm := "('" + hostMembers[0] + "', '" + hostMembers[1] + "')"

	// A channel's people: the host's row goes where the owner is one already (its own row, or
	// everyone, or all of ir_web) and it has nothing of its own (what wakes it is a person's
	// default, no nick); else it becomes the owner's.
	if err := exec("channel_members", true, `DELETE FROM channel_members WHERE member IN `+hm+` AND (
			EXISTS (SELECT 1 FROM channel_members o WHERE o.channel = channel_members.channel AND o.member = ?)
			OR (triggers IN ('', 'all') AND nick = '' AND EXISTS (SELECT 1 FROM channel_members o
				WHERE o.channel = channel_members.channel AND o.member IN (?, ?))))`,
		member, everyoneRow, webApp+"/*"); err != nil {
		return err
	}
	// Both host rows in one channel: the one written first stays.
	if err := exec("channel_members", true, `DELETE FROM channel_members WHERE member = ? AND EXISTS (
			SELECT 1 FROM channel_members o WHERE o.channel = channel_members.channel AND o.member = ?)`,
		hostMembers[1], hostMembers[0]); err != nil {
		return err
	}
	if err := exec("channel_members.member (owner)", false, `UPDATE channel_members SET member = ? WHERE member IN `+hm, member); err != nil {
		return err
	}
	// What wakes an agent, from whom: the host's entries are the owner's.
	for _, m := range hostMembers {
		if err := exec("channel_members.triggers (owner)", false, `UPDATE channel_members SET triggers = replace(triggers, ?, ?) WHERE instr(triggers, ?) > 0`,
			`"`+m+`"`, `"`+member+`"`, `"`+m+`"`); err != nil {
			return err
		}
	}

	// How far it read, its @ marks: the farther of the owner's and the host's.
	for _, t := range []struct{ table, col string }{{"channel_reads", "reader"}, {"channel_ats", "reader"}} {
		if err := exec(t.table+"."+t.col+" (owner)", false, `UPDATE `+t.table+` SET seq = MAX(seq, (SELECT MAX(h.seq) FROM `+t.table+` h
				WHERE h.channel = `+t.table+`.channel AND h.`+t.col+` IN `+hm+`))
			WHERE `+t.col+` = ? AND EXISTS (SELECT 1 FROM `+t.table+` h WHERE h.channel = `+t.table+`.channel AND h.`+t.col+` IN `+hm+`)`,
			member); err != nil {
			return err
		}
		if err := exec(t.table, true, `DELETE FROM `+t.table+` WHERE `+t.col+` IN `+hm+` AND EXISTS (
				SELECT 1 FROM `+t.table+` o WHERE o.channel = `+t.table+`.channel AND o.`+t.col+` = ?)`, member); err != nil {
			return err
		}
		if err := exec(t.table, true, `DELETE FROM `+t.table+` WHERE `+t.col+` = ? AND EXISTS (
				SELECT 1 FROM `+t.table+` o WHERE o.channel = `+t.table+`.channel AND o.`+t.col+` = ?)`, hostMembers[1], hostMembers[0]); err != nil {
			return err
		}
		if err := exec(t.table+"."+t.col+" (owner)", false, `UPDATE `+t.table+` SET `+t.col+` = ? WHERE `+t.col+` IN `+hm, member); err != nil {
			return err
		}
	}
	if err := exec("channel_reads.name (owner)", false, `UPDATE channel_reads SET name = ? WHERE reader = ? AND name IN ('Iridium', '主机', '本机')`, ownerName, member); err != nil {
		return err
	}

	// Favorites and reactions are the owner's; one it has already, the host's goes.
	for _, t := range []struct{ table, col string }{{"favorites", "member"}, {"channel_reactions", "member"}} {
		if err := exec(t.table+"."+t.col+" (owner)", false, `UPDATE OR IGNORE `+t.table+` SET `+t.col+` = ? WHERE `+t.col+` IN `+hm, member); err != nil {
			return err
		}
		if err := exec(t.table, true, `DELETE FROM `+t.table+` WHERE `+t.col+` IN `+hm); err != nil {
			return err
		}
	}

	// Messages: the host's are a person's (its window, its ir, its page), the owner's; Iridium's
	// own lines (the author "iridium") are system's. A turn's origin likewise.
	if err := exec("channel_messages.author (owner)", false, `UPDATE channel_messages SET author = ?,
			name = CASE WHEN name IN ('Iridium', '主机', '本机', '') THEN ? ELSE name END WHERE author = ?`, owner, ownerName, hostID); err != nil {
		return err
	}
	if err := exec("channel_messages.author (system)", false, `UPDATE channel_messages SET author = ? WHERE author = ?`, systemID, noteUser); err != nil {
		return err
	}
	if err := exec("channel_messages.origin (owner)", false, `UPDATE channel_messages SET origin = ? WHERE origin = ?`, owner, hostID); err != nil {
		return err
	}
	if err := exec("channel_recalls.by (owner)", false, `UPDATE channel_recalls SET by = ? WHERE by IN (?, ?, ?)`, owner, hostID, hostMembers[0], hostMembers[1]); err != nil {
		return err
	}
	for _, col := range []string{"creator", "named_by"} {
		if err := exec("channels."+col+" (owner)", false, `UPDATE channels SET `+col+` = ? WHERE `+col+` = ?`, owner, hostID); err != nil {
			return err
		}
	}

	// What was given to the agents: Iridium's relays and lines (the tag Iridium, "@<agent>", a
	// turn resumed; the terminal Iridium) are system's; the rest the host gave, the owner's.
	if err := exec("inputs.terminal (system)", false, `UPDATE inputs SET terminal = ? WHERE terminal = ?
			OR (terminal = ? AND (tag IN ('Iridium', 'quota-resume') OR substr(tag, 1, 1) = '@'))`, systemID, oldIridium, hostID); err != nil {
		return err
	}
	if err := exec("inputs.terminal (owner)", false, `UPDATE inputs SET terminal = ? WHERE terminal = ?`, owner, hostID); err != nil {
		return err
	}
	// Usage: the turns the host began, the owner's (which of them Iridium's relays began, the
	// rows do not say); those Iridium's own lines began, system's.
	if err := exec("usage.terminal (system)", false, `UPDATE usage SET terminal = ? WHERE terminal = ?`, systemID, oldIridium); err != nil {
		return err
	}
	for _, t := range []string{"usage", "openers", "secret_uses"} {
		if err := exec(t+".terminal (owner)", false, `UPDATE `+t+` SET terminal = ? WHERE terminal = ?`, owner, hostID); err != nil {
			return err
		}
	}

	// The host's rules: the owner's where it has none of its own. Who set Claude's owner.
	if err := exec("permissions.terminal (owner)", false, `UPDATE OR IGNORE permissions SET terminal = ? WHERE terminal = ?`, owner, hostID); err != nil {
		return err
	}
	if err := exec("permissions", true, `DELETE FROM permissions WHERE terminal = ?`, hostID); err != nil {
		return err
	}
	if err := exec("permissions.rules (owner)", false, `UPDATE permissions SET rules = replace(rules, '"by":"local"', ?) WHERE instr(rules, '"by":"local"') > 0`, `"by":"`+owner+`"`); err != nil {
		return err
	}

	// The host's GitHub, the owner's where it has none.
	if err := exec("meta github (owner)", false, `UPDATE OR IGNORE meta SET key = ? WHERE key = ?`, "github:"+owner, "github:"+hostID); err != nil {
		return err
	}
	if err := exec("meta", true, `DELETE FROM meta WHERE key = ?`, "github:"+hostID); err != nil {
		return err
	}
	// A script last changed by the host: by the owner.
	for _, col := range []string{"made", "changed"} {
		for _, m := range hostMembers {
			if err := exec("channel_scripts."+col+" (owner)", false, `UPDATE channel_scripts SET `+col+` = replace(`+col+`, ?, ?) WHERE instr(`+col+`, ?) > 0`,
				`"member":"`+m+`"`, `"member":"`+member+`"`, `"member":"`+m+`"`); err != nil {
				return err
			}
		}
	}
	return nil
}

// LocalLeft counts the rows that still name the host, by "table.column": what MergeLocal leaves
// on purpose (another side's, a place) and what it missed.
func (s *Store) LocalLeft() (map[string]int64, error) {
	out := map[string]int64{}
	checks := []struct{ key, q string }{
		{"channel_members.member", `SELECT COUNT(*) FROM channel_members WHERE member IN ('local/*', 'local/local')`},
		{"channel_reads.reader", `SELECT COUNT(*) FROM channel_reads WHERE reader IN ('local/*', 'local/local', 'local')`},
		{"channel_messages.author", `SELECT COUNT(*) FROM channel_messages WHERE author IN ('local', 'iridium')`},
		{"channel_messages.origin", `SELECT COUNT(*) FROM channel_messages WHERE origin = 'local'`},
		{"channels.creator", `SELECT COUNT(*) FROM channels WHERE creator = 'local' OR named_by = 'local'`},
		{"inputs.terminal", `SELECT COUNT(*) FROM inputs WHERE terminal IN ('local', 'Iridium')`},
		{"usage.terminal", `SELECT COUNT(*) FROM usage WHERE terminal IN ('local', 'Iridium')`},
		{"openers.terminal", `SELECT COUNT(*) FROM openers WHERE terminal = 'local'`},
		{"permissions", `SELECT COUNT(*) FROM permissions WHERE terminal = 'local' OR instr(rules, '"by":"local"') > 0`},
		{"inputs.login (another side's)", `SELECT COUNT(*) FROM inputs WHERE login = 'local'`},
	}
	for _, c := range checks {
		var n int64
		if err := s.db.QueryRow(c.q).Scan(&n); err != nil {
			return nil, fmt.Errorf("%s: %w", c.key, err)
		}
		if n > 0 {
			out[c.key] = n
		}
	}
	return out, nil
}
