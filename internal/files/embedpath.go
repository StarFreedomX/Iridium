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
	embedImage          = regexp.MustCompile(`!\[((?:\\.|[^\]\\\n])*)\]\([ \t]*(?:<([^<>\n]+)>|((?:[^()<>\n]|\([^()\n]*\))+?))(?:[ \t]+(?:"[^"\n]*"|'[^'\n]*'))?[ \t]*\)`)
	standaloneCodeEmbed = regexp.MustCompile("(?m)^([ \t]*)`[ \t]*(" + embedImage.String() + ")[ \t]*`([ \t]*)$")
	inlineCode          = regexp.MustCompile("``[^\n]*?``|`[^`\n]+`")
	urlScheme           = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]+:`) // two letters at least: C:\ is a path
)

func cleanEmbedPath(raw string) string {
	p := strings.TrimSpace(raw)
	p = strings.TrimPrefix(p, "file://localhost")
	p = strings.TrimPrefix(p, "file://")
	return strings.TrimSpace(p)
}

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
// it gives none ("") stays as written. A backtick-wrapped ![caption](path) alone on its own line
// (outside fenced code) is also unwrapped when id succeeds; failed standalone code lines stay as
// written so syntax examples are never broken.
func embeds(text string, id func(path string, fromCode bool) string) string {
	if !strings.Contains(text, "![") {
		return text
	}
	return prose(text, fence, func(s string) string {
		s = standaloneCodeEmbed.ReplaceAllStringFunc(s, func(all string) string {
			m := standaloneCodeEmbed.FindStringSubmatch(all)
			path := cleanEmbedPath(m[4] + m[5])
			if path == "" || urlScheme.MatchString(path) {
				return all
			}
			if ref := id(path, true); ref != "" {
				return m[1] + "![" + m[3] + "](ir:" + ref + ")" + m[6]
			}
			return all
		})
		return prose(s, inlineCode, func(s string) string {
			return embedImage.ReplaceAllStringFunc(s, func(all string) string {
				m := embedImage.FindStringSubmatch(all)
				path := cleanEmbedPath(m[2] + m[3])
				if path == "" || urlScheme.MatchString(path) {
					return all
				}
				if ref := id(path, false); ref != "" {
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
// EmbedFailure records one unbackticked ![caption](path) that failed to link during EmbedWith.
type EmbedFailure struct {
	Path string
	Err  error
}

func (s *Service) Embed(session, text string, link func(path string) (api.FileLink, error)) string {
	out, _ := s.EmbedWith(session, text, link)
	return out
}

// EmbedWith is Embed and also returns the unbackticked paths that could not be linked.
func (s *Service) EmbedWith(session, text string, link func(path string) (api.FileLink, error)) (string, []EmbedFailure) {
	var failed []EmbedFailure
	out := embeds(text, func(path string, fromCode bool) string {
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
			if !fromCode {
				s.o.Logf("files: %s shows %s: %v", session, path, err)
				failed = append(failed, EmbedFailure{Path: path, Err: err})
			}
			return ""
		}
		if s.embedded(session, path) != l.File.Ref {
			if err := s.keepVisualization(session, path, l.File.Ref); err != nil {
				s.o.Logf("files: %s shows %s: %v", session, path, err)
			}
		}
		return l.File.Ref
	})
	return out, failed
}

// ShowsPath: text shows a file by its path, outside code.
func ShowsPath(text string) bool {
	found := false
	embeds(text, func(string, bool) string {
		found = true
		return ""
	})
	return found
}

// EmbeddedText is text of session's record with the paths Embed linked as their links.
func (s *Service) EmbeddedText(session, text string) string {
	return embeds(text, func(path string, _ bool) string { return s.embedded(session, path) })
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
