package cli

import (
	"cmp"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	cu "github.com/kumoSleeping/iridium/icu"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/passthrough"
)

func joinScreenResultText(rep api.CUResult) string {
	text := strings.TrimSpace(rep.Text)
	if rep.Error != "" && !strings.Contains(text, rep.Error) {
		if text != "" {
			text += "\n"
		}
		text += "error: " + rep.Error
	}
	return text
}

// withVideo puts a recording in a file on this computer and says where after text.
func withVideo(text, video string) (string, error) {
	if video == "" {
		return text, nil
	}
	b, err := base64.StdEncoding.DecodeString(video)
	if err != nil {
		return "", fmt.Errorf("icu: decode the recording: %w", err)
	}
	path, err := cu.SaveRecording(b)
	if err != nil {
		return "", fmt.Errorf("icu: save the recording: %w", err)
	}
	return strings.TrimSpace(text + "\nvideo: " + path), nil
}

func screenFailMsg(kind string) string {
	if kind == "icu" {
		return "cu command failed"
	}
	return kind + " command failed"
}

func formatScreenTurnResult(kind string, rep api.CUResult, noImage bool, defaultMIME string) (passthrough.Result, error) {
	if !rep.OK && rep.Text == "" && rep.MarkedBase64 == "" && rep.RawBase64 == "" && rep.VideoBase64 == "" {
		return passthrough.Result{}, errors.New(cmp.Or(strings.TrimSpace(rep.Error), screenFailMsg(kind)))
	}
	text, err := withVideo(joinScreenResultText(rep), rep.VideoBase64)
	if err != nil {
		return passthrough.Result{}, err
	}
	out := passthrough.Result{Text: text}
	imgB64 := cmp.Or(rep.MarkedBase64, rep.RawBase64)
	if imgB64 != "" && !noImage {
		mime := cmp.Or(rep.MIME, defaultMIME)
		if raw, err := base64.StdEncoding.DecodeString(imgB64); err == nil && len(raw) > 0 {
			if compressed, cmime, _, _, cerr := cu.CompressForTurn(raw, cu.DefaultMaxWidth, cu.DefaultQuality); cerr == nil {
				mime = cmime
				imgB64 = base64.StdEncoding.EncodeToString(compressed)
			}
		}
		out.MIME = mime
		out.Image = "data:" + mime + ";base64," + imgB64
	}
	return out, nil
}

func writeScreenCLIResult(cmdName string, rep api.CUResult, noImage bool, savePath, defaultMIME string, failOnNotOK bool, out io.Writer) error {
	if !rep.OK && rep.Text == "" && rep.MarkedBase64 == "" && rep.RawBase64 == "" && rep.VideoBase64 == "" {
		return errors.New(cmp.Or(strings.TrimSpace(rep.Error), screenFailMsg(cmdName)))
	}
	text, err := withVideo(joinScreenResultText(rep), rep.VideoBase64)
	if err != nil {
		return err
	}
	imgB64 := cmp.Or(rep.MarkedBase64, rep.RawBase64)
	var note string
	if imgB64 != "" {
		raw, err := base64.StdEncoding.DecodeString(imgB64)
		if err != nil {
			return fmt.Errorf("ir %s: decode screenshot: %w", cmdName, err)
		}
		if noImage {
			note = "[screenshot skipped (--no-image)]"
		} else if savePath != "" {
			if err := os.MkdirAll(filepath.Dir(savePath), 0o755); err != nil {
				return fmt.Errorf("ir %s: save %s: %w", cmdName, savePath, err)
			}
			if err := os.WriteFile(savePath, raw, 0o644); err != nil {
				return fmt.Errorf("ir %s: save %s: %w", cmdName, savePath, err)
			}
			note = fmt.Sprintf("[screenshot saved to %s (%d KB)]", savePath, (len(raw)+1023)/1024)
		} else {
			ext := strings.TrimPrefix(cmp.Or(rep.MIME, defaultMIME), "image/")
			if rep.OutW > 0 && rep.OutH > 0 {
				note = fmt.Sprintf("[screenshot captured (%dx%d %s, %d KB); pass --save <path> to write to disk]", rep.OutW, rep.OutH, ext, (len(raw)+1023)/1024)
			} else {
				note = fmt.Sprintf("[screenshot captured (%s, %d KB); pass --save <path> to write to disk]", ext, (len(raw)+1023)/1024)
			}
		}
	}
	if text != "" {
		fmt.Fprintln(out, text)
	}
	if note != "" {
		fmt.Fprintln(out, note)
	}
	if failOnNotOK && !rep.OK {
		return errors.New(cmp.Or(strings.TrimSpace(rep.Error), screenFailMsg(cmdName)))
	}
	return nil
}
