package h264

import (
	"bytes"
	"testing"
)

func TestFramerSplitAndQuietFlush(t *testing.T) {
	sps := []byte{0, 0, 0, 1, 0x67, 0x42, 0x00, 0x29, 0xAA}
	pps := []byte{0, 0, 0, 1, 0x68, 0xCE, 0x38, 0x80}
	idr := []byte{0, 0, 0, 1, 0x65, 0x88, 0x01}
	p1 := []byte{0, 0, 0, 1, 0x41, 0x9A, 0x11}
	p2 := []byte{0, 0, 0, 1, 0x41, 0x9A, 0x22}
	raw := bytes.Join([][]byte{sps, pps, idr, p1, p2}, nil)

	var f Framer
	var got []Frame
	// Feed in awkward small chunks to exercise split start codes.
	for i := 0; i < len(raw); i += 5 {
		got = append(got, f.Push(raw[i:min(len(raw), i+5)])...)
	}
	if len(got) != 2 {
		t.Fatalf("before quiet flush: got %d frames, want 2 (IDR, P1)", len(got))
	}
	if !got[0].Key || SPSCodec(got[0].Data) != "avc1.420029" || !bytes.Equal(got[0].Data, bytes.Join([][]byte{sps, pps, idr}, nil)) {
		t.Fatalf("keyframe mismatch: key=%v codec=%q len=%d", got[0].Key, SPSCodec(got[0].Data), len(got[0].Data))
	}
	if got[1].Key || !bytes.Equal(got[1].Data, p1) {
		t.Fatalf("P1 mismatch: key=%v data=%x", got[1].Key, got[1].Data)
	}
	flushed := f.FlushQuiet()
	if len(flushed) != 1 || flushed[0].Key || !bytes.Equal(flushed[0].Data, p2) {
		t.Fatalf("quiet flush P2 mismatch: %+v", flushed)
	}
	if extra := f.FlushQuiet(); len(extra) != 0 {
		t.Fatalf("second flush should be empty, got %d", len(extra))
	}
}
