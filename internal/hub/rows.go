package hub

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/kumoSleeping/iridium/internal/api"
)

// rowsSent is a list state as a stream has it: its rows in order.
type rowsSent []rowSent

type rowSent struct{ id, raw string }

// rowsOf is v's rows, those of was not read again; ok false: v is no list.
func rowsOf(v []byte, was rowsSent) (rowsSent, bool) {
	var raws []json.RawMessage
	if json.Unmarshal(v, &raws) != nil || raws == nil {
		return nil, false
	}
	known := make(map[string]string, len(was))
	for _, r := range was {
		known[r.raw] = r.id
	}
	rows := make(rowsSent, len(raws))
	for i, raw := range raws {
		id, ok := known[string(raw)]
		if !ok {
			var r struct {
				ID string `json:"id"`
			}
			if json.Unmarshal(raw, &r) != nil || r.ID == "" {
				return nil, false
			}
			id = r.ID
		}
		rows[i] = rowSent{id, string(raw)}
	}
	return rows, true
}

// change is what makes was into now; ok false: now is as well sent whole (rows that did not change
// are in another order, or more changed than not).
func (was rowsSent) change(now rowsSent) (c api.RowsChange, ok bool) {
	old := make(map[string]string, len(was))
	for _, r := range was {
		old[r.id] = r.raw
	}
	same := make(map[string]bool, len(now))
	var kept, before []string
	for i, r := range now {
		if old[r.id] == r.raw {
			same[r.id] = true
			kept = append(kept, r.id)
		} else {
			c.Set = append(c.Set, api.RowAt{At: i, Row: json.RawMessage(r.raw)})
		}
		delete(old, r.id)
	}
	if len(c.Set) > len(kept) {
		return c, false
	}
	for _, r := range was {
		if _, gone := old[r.id]; gone {
			c.Gone = append(c.Gone, r.id)
		} else if same[r.id] {
			before = append(before, r.id)
		}
	}
	return c, slices.Equal(before, kept)
}

// stateFor is the "state" event of key as v for this stream, nil if it has it already: whole, or
// for one of Rows it was sent before, what changed since.
func (s *Sub) stateFor(key string, v []byte) []byte {
	if s.Rows != nil && s.Rows(key) {
		was, had := s.rows[key]
		now, ok := rowsOf(v, was)
		if !ok {
			delete(s.rows, key)
		} else {
			s.rows[key] = now
			if had && slices.Equal(was, now) {
				return nil
			}
			if c, ok := was.change(now); had && ok {
				b, _ := json.Marshal(c)
				return fmt.Appendf(nil, `{"key":%q,"rows":%s}`, key, b)
			}
		}
	}
	return fmt.Appendf(nil, `{"key":%q,"value":%s}`, key, v)
}
