// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"
)

func clearPastedImage() {
	ctx.pastedImage = nil
	ctx.imageReceiver = ""
	ctx.TextInput.SetLabel("")
}

func readPaste() ([]byte, string, error) {
	var name string
	var list, read []string
	if runtime.GOOS == "linux" {
		switch {
		case os.Getenv("WAYLAND_DISPLAY") != "":
			name, list, read = "wl-paste", []string{"--list-types"}, []string{"--no-newline", "--type"}
		case os.Getenv("DISPLAY") != "":
			name = "xclip"
			read = []string{"-selection", "clipboard", "-o", "-t"}
			list = append(read, "TARGETS")
		}
	}
	if name == "" {
		text, err := safeReadClipboard()
		return nil, text, err
	}
	readCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	formats, err := clipboardOutput(readCtx, 64<<10, name, list...)
	if errors.Is(err, exec.ErrNotFound) {
		text, err := safeReadClipboard()
		return nil, text, err
	}
	if err != nil {
		return nil, "", err
	}
	offered := strings.Fields(string(formats))
	for _, target := range []string{"image/png", "image/jpeg", "text/plain;charset=utf-8", "UTF8_STRING", "text/plain", "STRING"} {
		if !slices.Contains(offered, target) {
			continue
		}
		data, err := clipboardOutput(readCtx, 100<<20, name, append(read, target)...)
		if err != nil {
			return nil, "", err
		}
		if !strings.HasPrefix(target, "image/") {
			return nil, string(data), nil
		}
		if http.DetectContentType(data) != target {
			return nil, "", fmt.Errorf("clipboard content changed or has an invalid image format")
		}
		return data, "", nil
	}
	return nil, "", fmt.Errorf("clipboard contains no supported text, PNG or JPEG image")
}

// clipboardOutput bounds both memory use and the lifetime of the clipboard helper.
func clipboardOutput(parent context.Context, limit int64, name string, args ...string) ([]byte, error) {
	procCtx, cancel := context.WithCancel(parent)
	defer cancel()
	cmd := exec.CommandContext(procCtx, name, args...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(out, limit+1))
	if int64(len(data)) > limit {
		err = fmt.Errorf("clipboard content exceeds %d bytes", limit)
	}
	if err != nil {
		cancel()
	}
	waitErr := cmd.Wait()
	if err != nil {
		return nil, err
	}
	if waitErr != nil {
		return nil, fmt.Errorf("read clipboard with %s: %w", name, waitErr)
	}
	return data, nil
}
