package store

import (
	"slices"
	"sync"
)

// voiceCache keeps, by channel, who has spoken in it: every row of the session list has them, each
// time it is built. Read once for all channels, then added to as a message is committed (add).
type voiceCache struct {
	mu sync.Mutex
	of map[string][]string
}

// add: who spoke in channel. Before the first read nothing is kept: that read finds it.
func (c *voiceCache) add(channel, who string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.of != nil && !slices.Contains(c.of[channel], who) {
		// A new list: one given out before (Voices) is not written in.
		c.of[channel] = append(slices.Clone(c.of[channel]), who)
	}
}

// Voices are the authors of what people said in channel, each once. Not to be changed.
func (s *Store) Voices(channel string) ([]string, error) {
	s.voices.mu.Lock()
	defer s.voices.mu.Unlock()
	if s.voices.of == nil {
		rows, err := s.db.Query(`SELECT DISTINCT channel, author FROM channel_messages WHERE kind = 'user' AND author <> ''`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		of := map[string][]string{}
		for rows.Next() {
			var ch, who string
			if err := rows.Scan(&ch, &who); err != nil {
				return nil, err
			}
			of[ch] = append(of[ch], who)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		s.voices.of = of
	}
	return s.voices.of[channel], nil
}
