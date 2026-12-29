package agentcolor

import (
	"errors"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/colorseq"
)

type tags map[string]string

func (m tags) SetColor(id, color string) error { m[id] = color; return nil }
func (m tags) SessionColor(id string) string   { return m[id] }

func TestAgentChoice(t *testing.T) {
	s := New(tags{})
	used := map[api.Color]bool{"#336699": true}
	// An unavailable preview may be replaced, an explicit choice must not be.
	if err := s.AssignNew("a", "room", "", "#33669a", used); err != nil || s.Get("a") == "" || colorseq.Conflicts(s.Get("a"), used) {
		t.Fatalf("%s: %v", s.Get("a"), err)
	}
	initial := s.Get("a")
	if err := s.AssignNew("b", "room", "#369", "green", used); !errors.Is(err, ErrColorTaken) || s.Get("b") != "" {
		t.Fatal(err)
	}
	if err := s.Recolor("a", "#33669a", used); !errors.Is(err, ErrColorTaken) || s.Get("a") != initial {
		t.Fatal(err)
	}
	if err := s.Recolor("a", "invalid", used); !errors.Is(err, ErrInvalidColor) || s.Get("a") != initial {
		t.Fatal(err)
	}
}
