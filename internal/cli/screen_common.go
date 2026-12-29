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
		mime, img := turnImage(imgB64, cmp.Or(rep.MIME, defaultMIME))
		out.MIME = mime
		out.Image = "data:" + mime + ";base64," + img
		if len(rep.Pictures) > 0 {
			// Several: each under a line saying what it is of, the one in force last.
			out.Content = []passthrough.Block{passthrough.TextBlock(text)}
			for i, p := range rep.Pictures {
				m, data := turnImage(p.Base64, p.MIME)
				out.Content = append(out.Content, passthrough.TextBlock(fmt.Sprintf("Picture %d: %s", i+1, p.Caption)), passthrough.Block{Type: "image", MIME: m, Data: data})
			}
			out.Content = append(out.Content, passthrough.TextBlock("The window now:"), passthrough.Block{Type: "image", MIME: mime, Data: img})
		}
	}
	return out, nil
}

// turnImage brings a picture to the size a turn takes.
func turnImage(b64, mime string) (string, string) {
	if raw, err := base64.StdEncoding.DecodeString(b64); err == nil && len(raw) > 0 {
		if compressed, cmime, _, _, err := cu.CompressForTurn(raw, cu.DefaultMaxWidth, cu.DefaultQuality); err == nil {
			return cmime, base64.StdEncoding.EncodeToString(compressed)
		}
	}
	return mime, b64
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
	if savePath != "" && !noImage {
		for i, p := range rep.Pictures {
			raw, err := base64.StdEncoding.DecodeString(p.Base64)
			if err != nil {
				return fmt.Errorf("ir %s: decode picture %d: %w", cmdName, i+1, err)
			}
			ext := filepath.Ext(savePath)
			path := fmt.Sprintf("%s.%d%s", strings.TrimSuffix(savePath, ext), i+1, ext)
			if err := os.WriteFile(path, raw, 0o644); err != nil {
				return fmt.Errorf("ir %s: save %s: %w", cmdName, path, err)
			}
			fmt.Fprintf(out, "[picture %d, %s, saved to %s]\n", i+1, p.Caption, path)
		}
	}
	if failOnNotOK && !rep.OK {
		return errors.New(cmp.Or(strings.TrimSpace(rep.Error), screenFailMsg(cmdName)))
	}
	return nil
}
