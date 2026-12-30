package store

import (
	"database/sql"
	"errors"

	"github.com/kumoSleeping/iridium/internal/api"
)

// Split the old cards into independent templates and appearances.
const splitCards = `
CREATE TABLE templates (id TEXT PRIMARY KEY, name TEXT NOT NULL, persona TEXT NOT NULL,
  folder TEXT NOT NULL DEFAULT '', sort REAL NOT NULL, created_at INTEGER NOT NULL);
CREATE TABLE appearances (id TEXT PRIMARY KEY, name TEXT NOT NULL,
  folder TEXT NOT NULL DEFAULT '', sort REAL NOT NULL, created_at INTEGER NOT NULL);
CREATE TABLE template_uses (login TEXT NOT NULL, template TEXT NOT NULL REFERENCES templates(id) ON DELETE CASCADE, at INTEGER NOT NULL, PRIMARY KEY(login,template));
CREATE TABLE appearance_uses (login TEXT NOT NULL, appearance TEXT NOT NULL REFERENCES appearances(id) ON DELETE CASCADE, at INTEGER NOT NULL, PRIMARY KEY(login,appearance));
INSERT INTO templates
 SELECT r.id,coalesce(nullif(trim(r.name),''),nullif(trim(r.agent_name),''),'Template'),p.persona,r.folder,r.sort,r.created_at
 FROM roles r JOIN profiles p ON p.key='r:'||r.id WHERE r.kind<>'decor' AND trim(p.persona)<>'';
INSERT INTO appearances
 SELECT r.id,coalesce(nullif(trim(r.name),''),nullif(trim(r.agent_name),''),'Appearance'),r.folder,r.sort,r.created_at
 FROM roles r WHERE r.kind='decor'
 OR EXISTS(SELECT 1 FROM profiles p WHERE p.key='r:'||r.id AND p.avatar<>'')
 OR EXISTS(SELECT 1 FROM avatars a WHERE a.key='r:'||r.id);
INSERT INTO template_uses SELECT login,role,at FROM role_uses WHERE role IN (SELECT id FROM templates);
INSERT INTO appearance_uses SELECT login,role,at FROM role_uses WHERE role IN (SELECT id FROM appearances);
ALTER TABLE profiles RENAME COLUMN face_role TO face_appearance;
UPDATE profiles SET face_appearance='' WHERE face_appearance<>'' AND face_appearance NOT IN (SELECT id FROM appearances);
INSERT INTO profiles(key,avatar,at) SELECT 'a:'||substr(key,3),avatar,at FROM profiles
 WHERE key GLOB 'r:*' AND avatar<>'' AND substr(key,3) IN (SELECT id FROM appearances);
UPDATE avatars SET key='a:'||substr(key,3) WHERE key GLOB 'r:*' AND substr(key,3) IN (SELECT id FROM appearances);
DELETE FROM profiles WHERE key GLOB 'r:*';
DELETE FROM avatars WHERE key GLOB 'r:*' OR key GLOB 'b:r:*';
DROP TABLE role_uses;`

// Migration 124 preserved the source ID and creation time in both libraries.
// Seed a separate default picture only for the two halves of one old card.
const templateAvatars = `
ALTER TABLE profiles ADD COLUMN face_template TEXT NOT NULL DEFAULT '';
INSERT INTO profiles(key,avatar,at)
 SELECT 't:'||t.id,p.avatar,p.at FROM templates t
 JOIN appearances a USING(id,created_at)
 JOIN profiles p ON p.key='a:'||a.id WHERE p.avatar<>'';
INSERT INTO avatars(key,image,large,version,at)
 SELECT 't:'||t.id,v.image,v.large,v.version,v.at FROM templates t
 JOIN appearances a USING(id,created_at)
 JOIN avatars v ON v.key='a:'||a.id;`

// 0.2.113 can still need RoleNamesBack on first boot. Keep even names from
// cards without a prompt until the following drop-memories upgrade.
func retireRoles(tx *sql.Tx) error {
	var hasMemories bool
	if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='memories')`).Scan(&hasMemories); err != nil {
		return err
	}
	if hasMemories {
		if _, err := tx.Exec(`ALTER TABLE memories ADD COLUMN role_name TEXT;
  UPDATE memories SET role_name=(SELECT name FROM roles WHERE id=substr(memories.owner,3)) WHERE owner GLOB 'r:*'`); err != nil {
			return err
		}
	}
	_, err := tx.Exec(`DROP TABLE roles`)
	return err
}

func (s *Store) PutTemplate(t api.Template) error {
	_, err := s.db.Exec(`INSERT INTO templates (id,name,persona,folder,sort,created_at) VALUES(?,?,?,?,?,?)
 ON CONFLICT(id) DO UPDATE SET name=excluded.name,persona=excluded.persona,folder=excluded.folder,sort=excluded.sort`, t.ID, t.Name, t.Persona, t.Folder, t.Sort, now())
	return err
}

func (s *Store) PutAppearance(a api.Appearance) error {
	_, err := s.db.Exec(`INSERT INTO appearances (id,name,folder,sort,created_at) VALUES(?,?,?,?,?)
 ON CONFLICT(id) DO UPDATE SET name=excluded.name,folder=excluded.folder,sort=excluded.sort`, a.ID, a.Name, a.Folder, a.Sort, now())
	return err
}

func (s *Store) Template(id string) (api.Template, bool, error) {
	var t api.Template
	err := s.db.QueryRow(`SELECT id,name,persona,folder,sort FROM templates WHERE id=?`, id).Scan(&t.ID, &t.Name, &t.Persona, &t.Folder, &t.Sort)
	if errors.Is(err, sql.ErrNoRows) {
		return t, false, nil
	}
	return t, err == nil, err
}

func (s *Store) Appearance(id string) (api.Appearance, bool, error) {
	var a api.Appearance
	err := s.db.QueryRow(`SELECT id,name,folder,sort FROM appearances WHERE id=?`, id).Scan(&a.ID, &a.Name, &a.Folder, &a.Sort)
	if errors.Is(err, sql.ErrNoRows) {
		return a, false, nil
	}
	return a, err == nil, err
}

func (s *Store) Templates(login string) ([]api.Template, error) {
	rows, err := s.db.Query(`SELECT id,name,persona,folder,sort,coalesce(u.at,0) FROM templates t LEFT JOIN template_uses u ON u.template=t.id AND u.login=? ORDER BY sort,created_at,id`, login)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []api.Template{}
	for rows.Next() {
		var t api.Template
		if err := rows.Scan(&t.ID, &t.Name, &t.Persona, &t.Folder, &t.Sort, &t.Used); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) Appearances(login string) ([]api.Appearance, error) {
	rows, err := s.db.Query(`SELECT id,name,folder,sort,coalesce(u.at,0) FROM appearances a LEFT JOIN appearance_uses u ON u.appearance=a.id AND u.login=? ORDER BY sort,created_at,id`, login)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []api.Appearance{}
	for rows.Next() {
		var a api.Appearance
		if err := rows.Scan(&a.ID, &a.Name, &a.Folder, &a.Sort, &a.Used); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) TemplateUsed(login, id string) error {
	_, err := s.db.Exec(`INSERT INTO template_uses VALUES(?,?,?) ON CONFLICT(login,template) DO UPDATE SET at=excluded.at`, login, id, now())
	return err
}

func (s *Store) AppearanceUsed(login, id string) error {
	_, err := s.db.Exec(`INSERT INTO appearance_uses VALUES(?,?,?) ON CONFLICT(login,appearance) DO UPDATE SET at=excluded.at`, login, id, now())
	return err
}

func (s *Store) DeleteTemplate(id string) error {
	return s.deleteCard(id, TemplateProfileKey(id), `UPDATE profiles SET face_template='' WHERE face_template=?`, `DELETE FROM templates WHERE id=?`)
}

func (s *Store) DeleteAppearance(id string) error {
	return s.deleteCard(id, AppearanceProfileKey(id), `UPDATE profiles SET face_appearance='' WHERE face_appearance=?`, `DELETE FROM appearances WHERE id=?`)
}

func (s *Store) deleteCard(id, key, unlink, remove string) error {
	defer s.facesChanged()
	return s.Tx(func(tx *sql.Tx) error {
		for _, q := range []struct{ sql, arg string }{
			{`DELETE FROM avatars WHERE key=?`, key}, {`DELETE FROM profiles WHERE key=?`, key},
			{unlink, id}, {remove, id},
		} {
			if _, err := tx.Exec(q.sql, q.arg); err != nil {
				return err
			}
		}
		return nil
	})
}
