package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

const webPagesSchema = `CREATE TABLE IF NOT EXISTS channel_webpages (
	id          TEXT PRIMARY KEY,
	scope       TEXT NOT NULL,
	target      TEXT NOT NULL,
	title       TEXT NOT NULL,
	kind        TEXT NOT NULL,
	path        TEXT NOT NULL DEFAULT '',
	entry       TEXT NOT NULL DEFAULT '',
	proc_id     TEXT NOT NULL DEFAULT '',
	port        INTEGER NOT NULL DEFAULT 0,
	access      TEXT NOT NULL DEFAULT 'all',
	allow_users TEXT NOT NULL DEFAULT '[]',
	created_by  TEXT NOT NULL DEFAULT '',
	created_at  INTEGER NOT NULL,
	updated_at  INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS channel_webpages_scope_target ON channel_webpages (scope, target, updated_at);`

// WebPage is an interactive web page mounted to a channel or guild (static file/dir or proxied service).
type WebPage struct {
	ID         string
	Scope      string // "channel" | "guild"
	Target     string // channel ID or guild ID
	Title      string
	Kind       string // "static" | "service"
	Path       string
	Entry      string
	ProcID     string
	Port       int
	Access     string // "all" | "members" | "selected"
	AllowUsers []string
	CreatedBy  string
	CreatedAt  int64
	UpdatedAt  int64
}

const webPageCols = `id, scope, target, title, kind, path, entry, proc_id, port, access, allow_users, created_by, created_at, updated_at`

func scanWebPage(r interface{ Scan(...any) error }) (WebPage, error) {
	var p WebPage
	var allowJSON string
	err := r.Scan(
		&p.ID, &p.Scope, &p.Target, &p.Title, &p.Kind,
		&p.Path, &p.Entry, &p.ProcID, &p.Port,
		&p.Access, &allowJSON, &p.CreatedBy, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return WebPage{}, err
	}
	if allowJSON != "" && allowJSON != "[]" {
		_ = json.Unmarshal([]byte(allowJSON), &p.AllowUsers)
	}
	return p, nil
}

func encodeAllowUsers(users []string) string {
	if len(users) == 0 {
		return "[]"
	}
	seen := make(map[string]struct{}, len(users))
	clean := make([]string, 0, len(users))
	for _, u := range users {
		u = strings.TrimSpace(u)
		if u == "" {
			continue
		}
		if _, ok := seen[u]; ok {
			continue
		}
		seen[u] = struct{}{}
		clean = append(clean, u)
	}
	if len(clean) == 0 {
		return "[]"
	}
	b, _ := json.Marshal(clean)
	return string(b)
}

// UpsertWebPage creates or replaces a web page record.
func (s *Store) UpsertWebPage(p WebPage) error {
	allowJSON := encodeAllowUsers(p.AllowUsers)
	_, err := s.db.Exec(
		`INSERT INTO channel_webpages (`+webPageCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET
			scope=excluded.scope,
			target=excluded.target,
			title=excluded.title,
			kind=excluded.kind,
			path=excluded.path,
			entry=excluded.entry,
			proc_id=excluded.proc_id,
			port=excluded.port,
			access=excluded.access,
			allow_users=excluded.allow_users,
			updated_at=excluded.updated_at`,
		p.ID, p.Scope, p.Target, p.Title, p.Kind,
		p.Path, p.Entry, p.ProcID, p.Port,
		p.Access, allowJSON, p.CreatedBy, p.CreatedAt, p.UpdatedAt,
	)
	return err
}

// WebPage returns a single web page by ID.
func (s *Store) WebPage(id string) (WebPage, bool, error) {
	row := s.db.QueryRow(`SELECT `+webPageCols+` FROM channel_webpages WHERE id = ?`, id)
	p, err := scanWebPage(row)
	if errors.Is(err, sql.ErrNoRows) {
		return WebPage{}, false, nil
	}
	if err != nil {
		return WebPage{}, false, err
	}
	return p, true, nil
}

// WebPagesByScope returns all web pages matching scope and target (or all pages if scope == "").
func (s *Store) WebPagesByScope(scope, target string) ([]WebPage, error) {
	var (
		rows *sql.Rows
		err  error
	)
	if scope == "" {
		rows, err = s.db.Query(`SELECT ` + webPageCols + ` FROM channel_webpages ORDER BY updated_at DESC, id ASC`)
	} else {
		rows, err = s.db.Query(`SELECT `+webPageCols+` FROM channel_webpages WHERE scope = ? AND target = ? ORDER BY updated_at DESC, id ASC`, scope, target)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WebPage
	for rows.Next() {
		p, err := scanWebPage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// DeleteWebPage removes a web page by ID, returning whether a row was deleted.
func (s *Store) DeleteWebPage(id string) (bool, error) {
	res, err := s.db.Exec(`DELETE FROM channel_webpages WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}
