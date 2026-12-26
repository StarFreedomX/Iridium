package ipo

import (
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"github.com/kumoSleeping/iridium/internal/ipo/h264"
)

const (
	VideoHostBitrate   = 4_000_000
	VideoRemoteBitrate = 1_500_000
	VideoMinBitrate    = 750_000
	VideoMaxSide       = 720
	VideoLowMaxSide    = 480
)

type VideoEvent struct {
	Stop, Key, Heartbeat, NoSoft bool
	W, H                         int
	MS                           int64
	Codec                        string
	Data                         []byte
}

func (e *Engine) VideoUnavailable(id string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.phones[id] != nil && e.phones[id].videoUnavailable
}

func (e *Engine) SetVideoUnavailable(id string, v bool) {
	ps := e.phone(id)
	e.mu.Lock()
	ps.videoUnavailable = v
	e.mu.Unlock()
}

// HelperStreamShell returns a base64-wrapped shell command (safe on Windows PowerShell 5.1)
// that verifies the deployed helper binary's full SHA-256 before exec'ing -stream.
func (e *Engine) HelperStreamShell(id string, bitrate int, noSoft bool) (string, bool) {
	arch := e.cachedABI(id)
	if arch == "" {
		return "", false
	}
	_, fullHash, hash16, ok := e.embeddedHelper(arch)
	if !ok {
		return "", false
	}
	maxSide := VideoMaxSide
	if bitrate <= VideoMinBitrate {
		maxSide = VideoLowMaxSide
	}
	extra := ""
	if noSoft || bitrate >= VideoHostBitrate {
		extra = " -no-soft"
	}
	body := fmt.Sprintf(`H=%s/%s%s; [ -x "$H" ] && [ "$(sha256sum "$H" 2>/dev/null | cut -d' ' -f1)" = "%s" ] || exit 91; exec "$H" -stream -bitrate %d -max-side %d%s`,
		helperDir, helperPrefix, hash16, fullHash, bitrate, maxSide, extra)
	return shellCmd(body), true
}

func ParseVideoLine(line string) (VideoEvent, bool) {
	l := strings.TrimSpace(line)
	if l == "S" {
		return VideoEvent{Stop: true}, true
	}
	if l == "P" {
		return VideoEvent{Heartbeat: true}, true
	}
	if l == "H" {
		return VideoEvent{NoSoft: true}, true
	}
	p := strings.SplitN(l, " ", 6)
	if len(p) != 6 || p[0] != "V" {
		return VideoEvent{}, false
	}
	w, e1 := strconv.Atoi(p[2])
	h, e2 := strconv.Atoi(p[3])
	ms, e3 := strconv.ParseInt(p[4], 10, 64)
	data, e4 := base64.StdEncoding.DecodeString(p[5])
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil || w <= 0 || h <= 0 || len(data) == 0 {
		return VideoEvent{}, false
	}
	key := p[1] == "1"
	var codec string
	if key {
		codec = h264.SPSCodec(data)
	}
	return VideoEvent{Key: key, W: w, H: h, MS: ms, Codec: codec, Data: data}, true
}
