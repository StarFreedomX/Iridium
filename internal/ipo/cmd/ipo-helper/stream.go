package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/kumoSleeping/iridium/internal/ipo/h264"
	"github.com/kumoSleeping/iridium/internal/ipo/imgutil"
)

const (
	screenrecordPath = "/system/bin/screenrecord"
	softAVCEncoder   = "c2.android.avc.encoder"
	streamMaxW       = 720
	streamCheckEvery = 900 * time.Millisecond
	streamRenewEvery = 170 * time.Second
	streamQuietFlush = 40 * time.Millisecond
	streamPadUnit    = 8192
)

type streamChunk struct {
	data []byte
	ms   int64
}
type probeRes struct {
	stop, ok bool
	w, h     int
}
type recProc struct {
	cmd         *exec.Cmd
	chunks      chan streamChunk
	eof, stopCh chan struct{}
	once        sync.Once
	wg          sync.WaitGroup
}

func startRec(ctx context.Context, w, h, bitrate int, useSoft bool, boot time.Time) (*recProc, error) {
	args := []string{"--output-format=h264", "--size", fmt.Sprintf("%dx%d", w, h), "--bit-rate", strconv.Itoa(bitrate)}
	if useSoft {
		args = append(args, "--codec-name", softAVCEncoder)
	}
	args = append(args, "-")
	cmd := exec.CommandContext(ctx, screenrecordPath, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	rp := &recProc{cmd: cmd, chunks: make(chan streamChunk), eof: make(chan struct{}), stopCh: make(chan struct{})}
	rp.wg.Add(1)
	go func() {
		defer rp.wg.Done()
		defer close(rp.eof)
		buf := make([]byte, 32*1024)
		for {
			n, rerr := stdout.Read(buf)
			if n > 0 {
				cp := make([]byte, n)
				copy(cp, buf[:n])
				select {
				case rp.chunks <- streamChunk{cp, time.Since(boot).Milliseconds()}:
				case <-rp.stopCh:
					return
				}
			}
			if rerr != nil {
				return
			}
		}
	}()
	return rp, nil
}

func (rp *recProc) stop() {
	if rp == nil {
		return
	}
	rp.once.Do(func() {
		close(rp.stopCh)
		if rp.cmd.Process != nil {
			_ = rp.cmd.Process.Kill()
		}
		rp.wg.Wait()
		_ = rp.cmd.Wait()
	})
}

func fitSize(ow, oh, maxSide int) (int, int) {
	if ow <= 0 || oh <= 0 {
		return 0, 0
	}
	if maxSide <= 0 {
		maxSide = streamMaxW
	}
	w, h, ss := ow, oh, min(ow, oh)
	if ss > maxSide {
		w, h = w*maxSide/ss, h*maxSide/ss
	}
	return max(2, w&^1), max(2, h&^1)
}

func probeStream(parent context.Context) probeRes {
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/system/bin/sh", "-c", imgutil.ScreenCheckBody).Output()
	res := probeRes{ok: err == nil && len(strings.TrimSpace(string(out))) > 0}
	for _, ln := range strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n") {
		l := strings.TrimSpace(ln)
		if l == "IPO_STATE:screen_off" || l == "IPO_STATE:secure" {
			return probeRes{stop: true}
		}
		if s, ok := strings.CutPrefix(l, "IPO_CUR_SIZE:"); ok {
			a, b, ok2 := strings.Cut(strings.TrimSpace(s), "x")
			if ok2 {
				if w, e1 := strconv.Atoi(strings.TrimSpace(a)); e1 == nil && w > 0 {
					if h, e2 := strconv.Atoi(strings.TrimSpace(b)); e2 == nil && h > 0 {
						res.w, res.h = w, h
					}
				}
			}
		}
	}
	return res
}

func runStream(bitrate, maxSide int, noSoft bool) {
	if bitrate <= 0 {
		bitrate = 4_000_000
	}
	if maxSide <= 0 {
		maxSide = streamMaxW
	}
	useSoft := !noSoft
	// Never read os.Stdin (it may already be closed under Linux/macOS Lite Bash);
	// rely on hangup/termination signals and stdout write errors to stop screenrecord.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM, syscall.SIGPIPE)
	defer stop()

	var rp *recProc
	defer func() { rp.stop() }()

	written, dirty, emitted, segEmitted := 0, false, false, false
	lastWrite := time.Now()
	writeAll := func(b []byte) {
		for len(b) > 0 {
			n, werr := os.Stdout.Write(b)
			written += n
			if werr != nil && werr != io.ErrShortWrite {
				stop()
				rp.stop()
				os.Exit(0)
			}
			b = b[n:]
		}
		lastWrite = time.Now()
	}
	emit := func(frames []h264.Frame, w, h int, ms int64) {
		for _, f := range frames {
			k := 0
			if f.Key {
				k = 1
			}
			hdr := fmt.Sprintf("V %d %d %d %d ", k, w, h, ms)
			line := make([]byte, len(hdr)+base64.StdEncoding.EncodedLen(len(f.Data))+1)
			copy(line, hdr)
			base64.StdEncoding.Encode(line[len(hdr):], f.Data)
			line[len(line)-1] = '\n'
			writeAll(line)
			dirty, emitted, segEmitted = true, true, true
		}
	}
	boot := time.Now()
	var framer h264.Framer
	var curW, curH int
	flushPad := func() {
		emit(framer.FlushQuiet(), curW, curH, time.Since(boot).Milliseconds())
		if !dirty {
			return
		}
		if rem := written % streamPadUnit; rem != 0 {
			pad := make([]byte, streamPadUnit-rem)
			for i := 0; i < len(pad)-1; i++ {
				pad[i] = ' '
			}
			pad[len(pad)-1] = '\n'
			writeAll(pad)
		}
		dirty = false
	}

	p0 := probeStream(ctx)
	if p0.stop {
		writeAll([]byte("S\n"))
		return
	}
	if curW, curH = fitSize(p0.w, p0.h, maxSide); curW == 0 {
		os.Exit(1)
	}
	var err error
	var recStart time.Time
	fallbackNoSoft := func() bool {
		if !useSoft || ctx.Err() != nil {
			return false
		}
		useSoft = false
		segEmitted = false
		framer = h264.Framer{}
		writeAll([]byte("H\n"))
		dirty = true
		flushPad()
		var ferr error
		if rp, ferr = startRec(ctx, curW, curH, bitrate, false, boot); ferr != nil {
			return false
		}
		recStart = time.Now()
		return true
	}
	if rp, err = startRec(ctx, curW, curH, bitrate, useSoft, boot); err != nil {
		if !fallbackNoSoft() {
			os.Exit(1)
		}
	} else {
		recStart = time.Now()
	}
	quiet := time.NewTimer(time.Hour)
	quiet.Stop()
	defer quiet.Stop()
	ticker := time.NewTicker(streamCheckEvery)
	defer ticker.Stop()
	probeCh, probing := make(chan probeRes, 1), false

	for {
		select {
		case <-ctx.Done():
			return
		case c := <-rp.chunks:
			emit(framer.Push(c.data), curW, curH, c.ms)
			quiet.Reset(streamQuietFlush)
		case <-quiet.C:
			flushPad()
		case <-rp.eof:
			flushPad()
			rp.stop()
			rp = nil
			if !segEmitted && fallbackNoSoft() {
				continue
			}
			if !emitted && ctx.Err() == nil {
				os.Exit(1)
			}
			return
		case <-ticker.C:
			if !probing {
				probing = true
				go func() { probeCh <- probeStream(ctx) }()
			}
		case pr := <-probeCh:
			probing = false
			if pr.stop {
				rp.stop()
				rp = nil
				writeAll([]byte("S\n"))
				return
			}
			nw, nh := fitSize(pr.w, pr.h, maxSide)
			rotated := nw > 0 && (nw != curW || nh != curH)
			if !rotated && time.Since(recStart) < streamRenewEvery {
				if emitted && pr.ok && time.Since(lastWrite) >= 3500*time.Millisecond {
					writeAll([]byte("P\n"))
					dirty = true
					flushPad()
				}
				continue
			}
			flushPad()
			rp.stop()
			rp = nil
			if rotated {
				curW, curH = nw, nh
			}
			framer = h264.Framer{}
			segEmitted = false
			if rp, err = startRec(ctx, curW, curH, bitrate, useSoft, boot); err != nil {
				if fallbackNoSoft() {
					continue
				}
				if !emitted && ctx.Err() == nil {
					os.Exit(1)
				}
				return
			}
			recStart = time.Now()
		}
	}
}
