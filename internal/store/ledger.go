package store

import (
	"database/sql"
	"encoding/json"

	"github.com/kumoSleeping/iridium/internal/ctx/ledger"
)

// ---- what each session was told (docs/inputs.md "账") ----

func (s *Store) getLedger(session, channel string, v any) bool {
	var data string
	if s.db.QueryRow(`SELECT data FROM ledgers WHERE session = ? AND channel = ?`, session, channel).Scan(&data) != nil {
		return false
	}
	return json.Unmarshal([]byte(data), v) == nil
}

func (s *Store) putLedger(session, channel string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO ledgers (session, channel, data, at) VALUES (?, ?, ?, ?)
		ON CONFLICT (session, channel) DO UPDATE SET data = excluded.data, at = excluded.at`, session, channel, string(b), now())
	return err
}

// ledgersOfBefore gives each session there was before the ledgers (an agent in a channel, or one
// given something) a ledger of a system prompt of before (migration 69).
func ledgersOfBefore(tx *sql.Tx) error {
	_, err := tx.Exec(`INSERT OR IGNORE INTO ledgers (session, channel, data, at)
		SELECT s, '', '{"prompt":0}', ? FROM (
			SELECT substr(member, 7) AS s FROM channel_members WHERE member LIKE 'agent:%'
			UNION SELECT session FROM injections WHERE session != '')`, now())
	return err
}

// SessionLedger is session's own ledger; false: none kept.
func (s *Store) SessionLedger(session string) (ledger.Session, bool) {
	var l ledger.Session
	return l, s.getLedger(session, "", &l)
}

// PutSessionLedger keeps l as session's own ledger.
func (s *Store) PutSessionLedger(session string, l ledger.Session) error {
	return s.putLedger(session, "", l)
}

// ChannelLedger is channel's ledger of session; false: none kept.
func (s *Store) ChannelLedger(session, channel string) (ledger.Channel, bool) {
	var l ledger.Channel
	if channel == "" {
		return l, false
	}
	return l, s.getLedger(session, channel, &l)
}

// PutChannelLedger keeps l as channel's ledger of session.
func (s *Store) PutChannelLedger(session, channel string, l ledger.Channel) error {
	if channel == "" {
		return nil
	}
	return s.putLedger(session, channel, l)
}

// ResetChannels forgets session's channel ledgers.
func (s *Store) ResetChannels(session string) error {
	_, err := s.db.Exec(`DELETE FROM ledgers WHERE session = ? AND channel != ''`, session)
	return err
}

// Backs are the sessions whose own ledger has work to go on with once their quota is back.
func (s *Store) Backs() []string {
	rows, err := s.db.Query(`SELECT session FROM ledgers WHERE channel = '' AND json_extract(data, '$.back') IS NOT NULL`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			out = append(out, id)
		}
	}
	return out
}
