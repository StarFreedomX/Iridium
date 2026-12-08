package store

import "testing"

// A folder found gone is kept with when it was first found so; found gone again it keeps that
// time; back, it is let go.
func TestGoneFolders(t *testing.T) {
	st, _ := open(t)
	here, there := GoneFolder{Path: "/w/a"}, GoneFolder{Computer: "m", Path: `C:\a`}
	if err := st.SetGone(here, 10); err != nil {
		t.Fatal(err)
	}
	st.SetGone(there, 20)
	st.SetGone(here, 30)
	got, err := st.GoneFolders()
	if err != nil || len(got) != 2 || got[here] != 10 || got[there] != 20 {
		t.Fatalf("gone: %v %v", got, err)
	}
	st.SetGone(here, 0)
	if got, _ := st.GoneFolders(); len(got) != 1 || got[there] != 20 {
		t.Fatalf("one back: %v", got)
	}
}
