// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func TestReadPaste(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux clipboard helpers")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	for _, name := range []string{"wl-paste", "xclip"} {
		helper := `#!/bin/sh
case "$*" in
    "--list-types"|"-selection clipboard -o -t TARGETS") printf '%s\n' "$FORMATS" ;;
    "--no-newline --type image/png"|"-selection clipboard -o -t image/png") printf '\211PNG\r\n\032\n\000\377' ;;
    "--no-newline --type image/jpeg"|"-selection clipboard -o -t image/jpeg") printf 'invalid' ;;
    "--no-newline --type UTF8_STRING"|"-selection clipboard -o -t UTF8_STRING") printf 'sample text' ;;
    *) exit 1 ;;
esac
`
		if err := os.WriteFile(filepath.Join(dir, name), []byte(helper), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("DISPLAY", ":1")
	for _, wayland := range []string{"wayland-0", ""} {
		t.Setenv("WAYLAND_DISPLAY", wayland)
		for _, tc := range []struct {
			formats, text string
			image, bad    bool
		}{
			{"UTF8_STRING\nimage/png", "", true, false},
			{"UTF8_STRING", "sample text", false, false},
			{"image/jpeg", "", false, true},
			{"image/bmp", "", false, true},
		} {
			t.Setenv("FORMATS", tc.formats)
			data, text, err := readPaste()
			if (err != nil) != tc.bad || text != tc.text || (data != nil) != tc.image || (tc.image && !bytes.Equal(data, []byte("\x89PNG\r\n\x1a\n\x00\xff"))) {
				t.Errorf("Wayland %q, formats %q: data %x, text %q, error %v", wayland, tc.formats, data, text, err)
			}
		}
	}
}

func TestDiscardPastedImageKeepsDraft(t *testing.T) {
	old := ctx
	t.Cleanup(func() { ctx = old })
	input := tview.NewInputField().SetText("draft").SetLabel("Image attached")
	input.Focus(nil)
	ctx = &AppContext{TextInput: input, pastedImage: []byte{1}, imageReceiver: "first"}
	if ev := globalKeys(tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone)); ev != nil {
		t.Fatal("Esc reached input")
	}
	if ctx.pastedImage != nil || ctx.imageReceiver != "" || input.GetLabel() != "" || input.GetText() != "draft" {
		t.Fatal("Esc should discard only the attachment")
	}
	ctx.pastedImage = []byte{1}
	ctx.imageReceiver = "first"
	ctx.CurrentReceiver.Id = "second"
	if ev := globalKeys(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone)); ev != nil || ctx.pastedImage != nil {
		t.Fatal("Enter should discard an attachment for a different chat")
	}
}
