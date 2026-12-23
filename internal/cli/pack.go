package cli

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/packs"
)

const packUsage = `usage: ir pack [--check] <folder|zip>
Checks an appearance pack and imports it into this Iridium; its id is the folder's or the zip's name.
  --check   say what an import would take, import nothing
What a pack is: ir api help packs/{id}
`

// cmdPack is ir pack: a folder or a zip sent whole to PUT internal/packs/{id}, which reads it.
func cmdPack(e *env, args []string) int {
	check, from := false, ""
	for _, a := range args {
		switch {
		case a == "-h" || a == "--help":
			fmt.Fprint(e.out, packUsage)
			return exitDone
		case a == "--check":
			check = true
		case strings.HasPrefix(a, "-") || from != "":
			return e.failf("ir pack: unexpected %q\n%s", a, packUsage)
		default:
			from = a
		}
	}
	if from == "" {
		fmt.Fprint(e.err, packUsage)
		return exitError
	}
	id, data, err := packZip(from)
	if err != nil {
		return failed(e.err, "pack", err)
	}
	path := "/v1/internal/packs/" + url.PathEscape(id)
	if check {
		path += "?check=1"
	}
	resp, err := e.sendRaw(http.MethodPut, path, "application/zip", data)
	if err != nil {
		return failed(e.err, "pack", err)
	}
	defer resp.Body.Close()
	var got api.PackImport
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		return failed(e.err, "pack", err)
	}
	did := "imported"
	if check {
		did = "checked, not imported:"
	}
	fmt.Fprintf(e.out, "%s %s (%s): %s\n", did, got.ID, got.Name, strings.Join(got.Slots, ", "))
	for _, f := range got.Ignored {
		fmt.Fprintf(e.out, "  not taken: %s: %s\n", f.File, f.Reason)
	}
	return exitDone
}

// packZip is the pack at from as a zip, and its id. Of a folder, the files at its top: no other is
// read.
func packZip(from string) (id string, data []byte, err error) {
	from, err = filepath.Abs(from)
	if err != nil {
		return "", nil, err
	}
	st, err := os.Stat(from)
	if err != nil {
		return "", nil, err
	}
	id = filepath.Base(from)
	if !st.IsDir() {
		if !strings.EqualFold(filepath.Ext(from), ".zip") {
			return "", nil, errors.New("a folder or a .zip")
		}
		id = strings.TrimSuffix(id, filepath.Ext(id))
		data, err = os.ReadFile(from)
	} else {
		data, err = zipTop(from)
	}
	if err == nil && !packs.ID(id) {
		err = fmt.Errorf("%q cannot be a pack's id: name the folder or zip with a-z, 0-9 and -, at most 32", id)
	}
	return id, data, err
}

func zipTop(dir string) ([]byte, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, f := range entries {
		if strings.HasPrefix(f.Name(), ".") || !f.Type().IsRegular() {
			continue
		}
		w, err := z.Create(f.Name())
		if err != nil {
			return nil, err
		}
		r, err := os.Open(filepath.Join(dir, f.Name()))
		if err != nil {
			return nil, err
		}
		// A file over what any may be is sent so far as to be seen to be.
		_, err = io.Copy(w, io.LimitReader(r, 2<<20))
		r.Close()
		if err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
