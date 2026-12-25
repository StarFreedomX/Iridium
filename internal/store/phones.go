package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/kumoSleeping/iridium/internal/fault"
	"github.com/kumoSleeping/iridium/internal/gate"
)

const PhonePrefix = "phone:"

func PhoneMachine(id string) string { return PhonePrefix + id }

var (
	ErrNoPhone    = fault.New(fault.NoSuchPhone, "no such phone")
	ErrPhoneTaken = fault.New(fault.PhoneTaken, "phone already added")
)

type Phone struct {
	ID      string
	Machine string
	Serial  string
	Name    string
	Model   string
	ADB     string
}

func (s *Store) Phones() ([]Phone, error) {
	rows, err := s.db.Query(`SELECT id, machine, serial, name, model, adb FROM phones ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Phone
	for rows.Next() {
		var p Phone
		if err := rows.Scan(&p.ID, &p.Machine, &p.Serial, &p.Name, &p.Model, &p.ADB); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) Phone(id string) (Phone, error) {
	var p Phone
	err := s.db.QueryRow(`SELECT id, machine, serial, name, model, adb FROM phones WHERE id = ?`, id).Scan(
		&p.ID, &p.Machine, &p.Serial, &p.Name, &p.Model, &p.ADB,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Phone{}, ErrNoPhone
	}
	return p, err
}

type phoneQueryer interface {
	Query(string, ...any) (*sql.Rows, error)
}

func phoneNameTaken(q phoneQueryer, name, exceptID string) (bool, error) {
	key := gate.NameKey(name)
	if key == "" {
		return false, nil
	}
	rows, err := q.Query(`SELECT id, name FROM phones`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, existing string
		if err := rows.Scan(&id, &existing); err != nil {
			return false, err
		}
		if id != exceptID && gate.NameKey(existing) == key {
			return true, nil
		}
	}
	return false, rows.Err()
}

func (s *Store) PhoneNameTaken(name, exceptID string) bool {
	taken, err := phoneNameTaken(s.db, name, exceptID)
	return err == nil && taken
}

func isPhoneUniqueErr(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") && strings.Contains(err.Error(), "phones.")
}

func newPhoneID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (s *Store) CreatePhone(p Phone) (Phone, error) {
	err := s.Tx(func(tx *sql.Tx) error {
		taken, err := phoneNameTaken(tx, p.Name, "")
		if err != nil {
			return err
		}
		if taken {
			return gate.ErrNameTaken
		}
		if p.ID == "" {
			p.ID = newPhoneID()
		}
		_, err = tx.Exec(`INSERT INTO phones (id, machine, serial, name, model, adb) VALUES (?, ?, ?, ?, ?, ?)`,
			p.ID, p.Machine, p.Serial, p.Name, p.Model, p.ADB)
		if isPhoneUniqueErr(err) {
			return ErrPhoneTaken
		}
		return err
	})
	if err != nil {
		return Phone{}, err
	}
	return p, nil
}

func (s *Store) UpdatePhone(id, name, serial, model, adb string) (Phone, error) {
	var out Phone
	err := s.Tx(func(tx *sql.Tx) error {
		var machine string
		if err := tx.QueryRow(`SELECT machine FROM phones WHERE id = ?`, id).Scan(&machine); errors.Is(err, sql.ErrNoRows) {
			return ErrNoPhone
		} else if err != nil {
			return err
		}
		taken, err := phoneNameTaken(tx, name, id)
		if err != nil {
			return err
		}
		if taken {
			return gate.ErrNameTaken
		}
		if _, err := tx.Exec(`UPDATE phones SET name = ?, serial = ?, model = ?, adb = ? WHERE id = ?`, name, serial, model, adb, id); err != nil {
			if isPhoneUniqueErr(err) {
				return ErrPhoneTaken
			}
			return err
		}
		out = Phone{ID: id, Machine: machine, Serial: serial, Name: name, Model: model, ADB: adb}
		return nil
	})
	if err != nil {
		return Phone{}, err
	}
	return out, nil
}

func (s *Store) SetPhoneModel(id, model string) error {
	if model == "" {
		return nil
	}
	_, err := s.db.Exec(`UPDATE phones SET model = ? WHERE id = ? AND model = ''`, model, id)
	return err
}

func (s *Store) DeletePhone(id string) error {
	defer s.accessChanged()
	return s.Tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM access WHERE machine = ?`, PhoneMachine(id)); err != nil {
			return err
		}
		res, err := tx.Exec(`DELETE FROM phones WHERE id = ?`, id)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNoPhone
		}
		return nil
	})
}
