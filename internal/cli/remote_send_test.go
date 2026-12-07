package cli

import (
	"bytes"
	"net"
	"net/http"
	"path/filepath"
	"sync"
	"testing"
)

// message.create at another Iridium's channel ("<node>/<id>"): sent as it is, nothing of it
// looked up here (no session of that id here to wait on).
func TestSendRemoteChannel(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "ir.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var paths []string
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		if r.URL.Path == "/v1/message.create" {
			w.Write([]byte(`[{"id":"5","content":"hi","_data":{"said":true}}]`))
			return
		}
		if r.URL.Path == "/v1/meta" {
			w.Write([]byte(`{"logins":[{"sn":0,"platform":"iridium","user":{"id":"me","name":"me"},"status":1}]}`))
			return
		}
		http.Error(w, `{"code":"no_such_session","message":"no such session"}`, http.StatusNotFound)
	})}
	go srv.Serve(ln)
	defer srv.Close()
	t.Setenv("IRIDIUM_SOCKET", sock)
	var out, errs bytes.Buffer
	code := run([]string{"api", "message.create", "channel_id=nodeapp/abc", "_data.text=hi"}, &out, &errs)
	mu.Lock()
	defer mu.Unlock()
	if code != 0 || errs.Len() != 0 {
		t.Errorf("exit %d, err %q, asked %v", code, errs.String(), paths)
	}
	for _, p := range paths {
		if p != "/v1/message.create" && p != "/v1/meta" {
			t.Errorf("asked %s too (%v)", p, paths)
		}
	}
}
