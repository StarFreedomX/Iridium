// Package h264 splits an Annex-B byte stream from Android screenrecord into
// access-unit frames, prepending cached SPS/PPS to every keyframe so late
// WebCodecs VideoDecoder subscribers can start from any keyframe.
package h264

import (
	"fmt"
	"slices"
)

const DefaultCodec = "avc1.420029"

type Frame struct {
	Data []byte
	Key  bool
}

type Framer struct {
	buf, sps, pps, cur []byte
	curKey, hasSlice   bool
}

func (f *Framer) Push(chunk []byte) []Frame {
	f.buf = append(f.buf, chunk...)
	var out []Frame
	for {
		i, n1 := findStartCode(f.buf, 0)
		if i < 0 {
			if len(f.buf) > 4 {
				f.buf = f.buf[len(f.buf)-4:]
			}
			break
		}
		j, _ := findStartCode(f.buf, i+n1)
		if j < 0 {
			if i > 0 {
				f.buf = append(f.buf[:0], f.buf[i:]...)
			}
			// Flush previous frame as soon as the next access unit header arrives (saves 1 frame latency).
			if f.hasSlice && len(f.buf) >= n1+2 {
				t := f.buf[n1] & 0x1F
				if t == 7 || t == 8 || t == 9 || ((t == 5 || t == 1) && (f.buf[n1+1]&0x80) != 0) {
					out = f.flushCur(out)
				}
			}
			break
		}
		out = f.feedNAL(f.buf[i:j], n1, out)
		f.buf = append(f.buf[:0], f.buf[j:]...)
	}
	return out
}

// FlushQuiet emits the trailing NAL left without a following start code when
// screenrecord goes quiet.
func (f *Framer) FlushQuiet() []Frame {
	var out []Frame
	if i, n := findStartCode(f.buf, 0); i >= 0 && i+n < len(f.buf) {
		out = f.feedNAL(f.buf[i:], n, out)
	}
	f.buf = f.buf[:0]
	return f.flushCur(out)
}

func (f *Framer) feedNAL(nal []byte, scLen int, out []Frame) []Frame {
	p := nal[scLen:]
	if len(p) == 0 {
		return out
	}
	switch p[0] & 0x1F {
	case 7: // SPS
		out = f.flushCur(out)
		f.sps = slices.Clone(nal)
	case 8: // PPS
		out = f.flushCur(out)
		f.pps = slices.Clone(nal)
	case 9: // AUD
		out = f.flushCur(out)
	case 5, 1: // IDR / non-IDR slice
		if f.hasSlice && len(p) >= 2 && (p[1]&0x80) != 0 {
			out = f.flushCur(out)
		}
		if !f.hasSlice {
			f.cur, f.curKey, f.hasSlice = f.cur[:0], (p[0]&0x1F) == 5, true
			if f.curKey && len(f.sps) > 0 && len(f.pps) > 0 {
				f.cur = append(append(f.cur, f.sps...), f.pps...)
			}
		}
		f.cur = append(f.cur, nal...)
	}
	return out
}

func (f *Framer) flushCur(out []Frame) []Frame {
	if !f.hasSlice || len(f.cur) == 0 {
		f.hasSlice, f.curKey, f.cur = false, false, f.cur[:0]
		return out
	}
	out = append(out, Frame{Data: slices.Clone(f.cur), Key: f.curKey})
	f.hasSlice, f.curKey, f.cur = false, false, f.cur[:0]
	return out
}

// SPSCodec extracts avc1.PPCCLL from the first SPS NAL in b, or returns DefaultCodec.
func SPSCodec(b []byte) string {
	for pos := 0; pos < len(b); {
		i, sc := findStartCode(b, pos)
		if i < 0 || i+sc+4 > len(b) {
			break
		}
		if (b[i+sc] & 0x1F) == 7 {
			return fmt.Sprintf("avc1.%02x%02x%02x", b[i+sc+1], b[i+sc+2], b[i+sc+3])
		}
		pos = i + sc + 1
	}
	return DefaultCodec
}

func findStartCode(b []byte, from int) (int, int) {
	for i := from; i+2 < len(b); i++ {
		if b[i] == 0 && b[i+1] == 0 && b[i+2] == 1 {
			if i > from && b[i-1] == 0 {
				return i - 1, 4
			}
			return i, 3
		}
	}
	return -1, 0
}
