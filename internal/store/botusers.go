package store

import (
	"database/sql"
	"fmt"

	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/ident"
)

// BotUsers is the upgrade 0.3.2-bot-users (kumo, 2026-12-24): each Bot, an app with logins of its
// own till then ("<node>/<app>/<login>"), is a login of this node ("<node>/bot:<app>") with the
// app's name, face, owner and times, its TOKEN apart (bot_tokens), and every place that named the
// app, its login or all of them names it. How many there were.
func (s *Store) BotUsers() (int, error) {
	defer s.accessChanged()
	defer s.loginsChanged()
	defer s.bindsChanged()
	defer s.facesChanged()
	defer s.shownChanged()
	n := 0
	err := s.Tx(func(tx *sql.Tx) error {
		apps, err := strs(tx, `SELECT id FROM apps WHERE type NOT IN (?, ?) AND id NOT IN (?, ?)
			AND NOT EXISTS (SELECT 1 FROM machines WHERE terminal = apps.id)`, gate.TypeComputer, gate.TypeIridium, s.Node(), oldWebApp)
		if err != nil {
			return err
		}
		n = len(apps)
		for _, app := range apps {
			if err := s.botUser(tx, app); err != nil {
				return fmt.Errorf("bot %s: %w", app, err)
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	s.msgs.changedAll()
	return n, nil
}

func (s *Store) botUser(tx *sql.Tx, app string) error {
	self, bot := s.Node(), ident.BotPrefix+app
	logins, err := strs(tx, `SELECT id FROM logins WHERE app = ?`, app)
	if err != nil {
		return err
	}
	rows := map[string]int64{}
	for _, login := range append(logins, "*") {
		if err := s.renameID(tx, oldBotID(self, app, login), ident.PersonOf(self, bot), nil, rows, false); err != nil {
			return err
		}
	}
	face := "login:" + ident.PersonOf(self, bot)
	for _, q := range []struct {
		sql  string
		args []any
	}{
		// Its login's own face went before the app's.
		{`UPDATE apps SET (avatar, avatar_version) = (SELECT image, version FROM avatars WHERE key = ?2)
			WHERE id = ?1 AND EXISTS (SELECT 1 FROM avatars WHERE key = ?2)`, []any{app, face}},
		{`DELETE FROM avatars WHERE key = ?1`, []any{face}},
		{`DELETE FROM logins WHERE app = ?1`, []any{app}},
		{`DELETE FROM meta WHERE key = 'app-managed-logins:' || ?1`, []any{app}},
		// A Bot has no grant of its own: it does what its owner may.
		{`DELETE FROM access WHERE who = ?1`, []any{ident.PersonOf(self, bot)}},
	} {
		if _, err := tx.Exec(q.sql, q.args...); err != nil {
			return err
		}
	}
	if err := s.renameID(tx, app, bot, nil, rows, false); err != nil {
		return err
	}
	for _, q := range []string{
		`INSERT INTO logins (app, id, name, owner, avatar, avatar_version, created_at, approved_at, last_active)
			SELECT ?2, id, name, owner, avatar, avatar_version, created_at, max(created_at, 1), last_seen_at FROM apps WHERE id = ?1`,
		`INSERT INTO bot_tokens (bot, hash) SELECT id, token_hash FROM apps WHERE id = ?1 AND token_hash IS NOT NULL AND ?2 <> ''`,
		`DELETE FROM apps WHERE id = ?1 AND ?2 <> ''`,
	} {
		if _, err := tx.Exec(q, bot, self); err != nil {
			return err
		}
	}
	return nil
}
