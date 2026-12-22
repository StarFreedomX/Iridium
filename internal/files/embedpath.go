package files

import (
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/kumoSleeping/iridium/internal/api"
)

// A reply shows a file by its path, as Markdown shows a picture: ![caption](/path/to/file). As the
// words are said the file is linked (links.go: copied, so that what was said stays as it was) and
// the path is written as its link, ![caption](ir:<id>). The agent's own record keeps the path:
// links/visualizations/<ref> says which link a session's path was given last (visualization.go
// keeps its snapshots so too), and a page of the record reads it there.

var (
	embedImage = regexp.MustCompile(`!\[((?:\\.|[^\]\\\n])*)\]\([ \t]*(?:<([^<>\n]+)>|((?:[^()<>\n]|\([^()\n]*\))+?))(?:[ \t]+(?:"[^"\n]*"|'[^'\n]*'))?[ \t]*\)`)
	inlineCode = regexp.MustCompile("``[^\n]*?``|`[^`\n]+`")
	urlScheme  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]+:`) // two letters at least: C:\ is a path
)

// prose is text with f applied to what is not code.
func prose(text string, code *regexp.Regexp, f func(string) string) string {
	var out strings.Builder
	at := 0
	for _, span := range code.FindAllStringIndex(text, -1) {
		out.WriteString(f(text[at:span[0]]))
		out.WriteString(text[span[0]:span[1]])
		at = span[1]
	}
	out.WriteString(f(text[at:]))
	return out.String()
}

// embeds is text with the path of each ![caption](path) outside code as the link id gives it; one
// it gives none ("") stays as written.
func embeds(text string, id func(path string) string) string {
	if !strings.Contains(text, "![") {
		return text
	}
	return prose(text, fence, func(s string) string {
		return prose(s, inlineCode, func(s string) string {
			return embedImage.ReplaceAllStringFunc(s, func(all string) string {
				m := embedImage.FindStringSubmatch(all)
				path := strings.TrimPrefix(strings.TrimSpace(m[2]+m[3]), "file://")
				if path == "" || urlScheme.MatchString(path) {
					return all
				}
				if ref := id(path); ref != "" {
					return "![" + m[1] + "](ir:" + ref + ")"
				}
				return all
			})
		})
	})
}

// Embed is text, said by session's agent, with the files it shows by path linked by link: a path
// as written, or with its %20 and the like read. One that cannot be linked now is given the link
// it had in the session, if any, else stays as written.
func (s *Service) Embed(session, text string, link func(path string) (api.FileLink, error)) string {
	return embeds(text, func(path string) string {
		l, err := link(path)
		if err != nil {
			if p, uerr := url.PathUnescape(path); uerr == nil && p != path {
				l, err = link(p)
			}
		}
		if err != nil {
			if id := s.embedded(session, path); id != "" {
				return id
			}
			s.o.Logf("files: %s shows %s: %v", session, path, err)
			return ""
		}
		if s.embedded(session, path) != l.File.Ref {
			if err := s.keepVisualization(session, path, l.File.Ref); err != nil {
				s.o.Logf("files: %s shows %s: %v", session, path, err)
			}
		}
		return l.File.Ref
	})
}

// EmbeddedText is text of session's record with the paths Embed linked as their links.
func (s *Service) EmbeddedText(session, text string) string {
	return embeds(text, func(path string) string { return s.embedded(session, path) })
}

// embedded is the link session's path, as written, was given last; "" none, or no longer given.
func (s *Service) embedded(session, path string) string {
	b, err := os.ReadFile(s.visualizationIndex(session, path))
	if err != nil {
		return ""
	}
	id := strings.TrimSpace(string(b))
	l, err := s.linkOf(id)
	if err != nil || l.Session != session {
		return ""
	}
	if _, err := s.given(l); err != nil {
		return ""
	}
	return id
}
