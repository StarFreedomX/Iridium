package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

// A channel whose folder is gone: archived for it (Gone), 重新检查 says so; its agent woken there
// anyway is not started, the channel says why as its error line (no error to who wrote); brought
// back by hand, refused with the path; its folder back, it is back.
func TestChannelFolderGone(t *testing.T) {
	t.Parallel()
	l := start(t)
	dir := filepath.Join(l.work, "gone")
	os.MkdirAll(dir, 0o700)
	ch := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: dir, Text: "first"})
	l.waitReply("web", ch, "ok: first")
	row := func() api.Session {
		t.Helper()
		for _, ss := range l.sessions("web") {
			if ss.ID == ch {
				return ss
			}
		}
		t.Fatalf("%s not listed", ch)
		return api.Session{}
	}
	var rc struct {
		Gone bool `json:"gone"`
	}
	os.RemoveAll(dir)
	l.want(200, "web", "POST", "/v1/internal/sessions/"+ch+"/recheck", nil, &rc)
	if s := row(); !rc.Gone || !s.Gone || !s.Archived {
		t.Fatalf("its folder gone: %v %+v", rc.Gone, s)
	}
	if code, _ := l.send("web", ch, api.Send{Text: "again"}); code != 200 {
		t.Fatalf("said with its folder gone: %d", code)
	}
	l.waitSaid("web", ch, "路径不存在："+dir)
	no := false
	if code := l.patch("web", ch, api.SessionPatch{Archived: &no}); code == 200 {
		t.Fatalf("brought back with its folder gone: %d", code)
	}
	os.MkdirAll(dir, 0o700)
	l.want(200, "web", "POST", "/v1/internal/sessions/"+ch+"/recheck", nil, &rc)
	if s := row(); rc.Gone || s.Gone || s.Archived {
		t.Fatalf("its folder back: %v %+v", rc.Gone, s)
	}
}
