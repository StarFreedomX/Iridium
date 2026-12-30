package ipo

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io"
	"strings"
	"sync"

	"github.com/kumoSleeping/iridium/internal/api"
)

//go:embed assets/*
var helperAssets embed.FS

type helperMetaCache struct {
	gz       []byte
	fullHash string
	hash16   string
	ok       bool
}

var (
	helperCacheMu sync.Mutex
	helperCache   = map[string]helperMetaCache{}

	clipJarOnce   sync.Once
	clipJarBytes  []byte
	clipJarFull   string
	clipJarHash16 string
)

// EmbeddedClipJar returns the precompiled ipo-clip.jar (app_process clipboard helper) and its SHA-256.
func EmbeddedClipJar() (jar []byte, fullHash, hash16 string, ok bool) {
	clipJarOnce.Do(func() {
		data, err := helperAssets.ReadFile("assets/ipo-clip.jar")
		if err != nil || len(data) == 0 {
			return
		}
		sum := sha256.Sum256(data)
		clipJarBytes = data
		clipJarFull = hex.EncodeToString(sum[:])
		clipJarHash16 = clipJarFull[:16]
	})
	return clipJarBytes, clipJarFull, clipJarHash16, len(clipJarBytes) > 0
}

// HelperABI maps an Android ro.product.cpu.abi value to an embedded helper arch ("arm64" or "amd64").
// When unsupported, arch is "" and code is a language-neutral api.PhoneFallback* constant.
func HelperABI(abi string) (arch, code string) {
	a := strings.ToLower(strings.TrimSpace(abi))
	switch {
	case strings.Contains(a, "arm64") || strings.Contains(a, "aarch64"):
		return "arm64", ""
	case strings.Contains(a, "x86_64") || strings.Contains(a, "amd64"):
		return "amd64", ""
	case strings.Contains(a, "armeabi") || a == "x86" || strings.Contains(a, "mips"):
		return "", api.PhoneFallbackUnsupportedABI
	default:
		return "", api.PhoneFallbackUnsupportedABI
	}
}

func digestHelperGZ(gz []byte) (fullHash, hash16 string, ok bool) {
	gr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return "", "", false
	}
	defer gr.Close()
	h := sha256.New()
	if _, err := io.Copy(h, gr); err != nil {
		return "", "", false
	}
	full := hex.EncodeToString(h.Sum(nil))
	return full, full[:16], true
}

// EmbeddedHelper returns the gzipped static helper binary and SHA-256 of the decompressed binary.
// Returns ok=false when the helper was not built into this binary.
func EmbeddedHelper(arch string) (gz []byte, fullHash, hash16 string, ok bool) {
	helperCacheMu.Lock()
	if c, found := helperCache[arch]; found {
		helperCacheMu.Unlock()
		return c.gz, c.fullHash, c.hash16, c.ok
	}
	helperCacheMu.Unlock()

	data, err := helperAssets.ReadFile("assets/ipo-helper-linux-" + arch + ".gz")
	if err != nil || len(data) == 0 {
		helperCacheMu.Lock()
		helperCache[arch] = helperMetaCache{ok: false}
		helperCacheMu.Unlock()
		return nil, "", "", false
	}
	full, h16, ok := digestHelperGZ(data)
	entry := helperMetaCache{gz: data, fullHash: full, hash16: h16, ok: ok}
	helperCacheMu.Lock()
	helperCache[arch] = entry
	helperCacheMu.Unlock()
	if !ok {
		return nil, "", "", false
	}
	return data, full, h16, true
}
