//go:build !windows

package webm

import (
	"bytes"
	"image"
	"os"
	"syscall"
	"testing"
	"time"
)

func benchCPU() time.Duration {
	var r syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &r)
	return time.Duration(r.Utime.Sec)*time.Second + time.Duration(r.Utime.Usec)*time.Microsecond +
		time.Duration(r.Stime.Sec)*time.Second + time.Duration(r.Stime.Usec)*time.Microsecond
}

func BenchmarkWindowSwitchCPU(b *testing.B) {
	a := syntheticDenseTextFrame(1280, 800, 0)
	c := syntheticAltWindow(1280, 800)
	le := NewLiveEncoder(1280, 800)
	le.Encode(a, 38, true)
	b.ResetTimer()
	cpu0 := benchCPU()
	for i := range b.N {
		if i%2 == 0 {
			le.Encode(c, 38, false)
		} else {
			le.Encode(a, 38, false)
		}
	}
	cpu := benchCPU() - cpu0
	b.ReportMetric(float64(cpu.Microseconds())/1000.0/float64(b.N), "cpu-ms/op")
	if la, err := os.ReadFile("/proc/loadavg"); err == nil {
		b.Logf("loadavg=%s", bytes.TrimSpace(la))
	}
}

func BenchmarkRecordWriterCPU(b *testing.B) {
	frames := make([]*image.RGBA, 30)
	for i := range frames {
		frames[i] = scene(1280, 800, i)
	}
	b.ResetTimer()
	cpu0 := benchCPU()
	for range b.N {
		wr := NewWriter(1280, 800)
		for i, im := range frames {
			wr.Add(im, time.Duration(i*200)*time.Millisecond, 24)
		}
		_ = wr.Bytes(6 * time.Second)
	}
	cpu := benchCPU() - cpu0
	b.ReportMetric(float64(cpu.Microseconds())/1000.0/float64(b.N), "cpu-ms/op")
	if la, err := os.ReadFile("/proc/loadavg"); err == nil {
		b.Logf("loadavg=%s", bytes.TrimSpace(la))
	}
}
