// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PalWorks/whatscli/config"
	"github.com/PalWorks/whatscli/messages"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func TestAttachmentPickerNavigation(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "Receipts")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "March invoice.pdf"), []byte("%PDF-"), 0600); err != nil {
		t.Fatal(err)
	}
	oldCtx, oldPages, oldFocus, oldName, oldDir := ctx, pages, overlayFocus, overlayName, config.Config.General.DownloadPath
	t.Cleanup(func() {
		ctx, pages, overlayFocus, overlayName, config.Config.General.DownloadPath = oldCtx, oldPages, oldFocus, oldName, oldDir
	})
	config.Config.General.DownloadPath = dir
	input := tview.NewInputField().SetText("draft")
	ctx = &AppContext{App: tview.NewApplication(), TextInput: input, TextView: tview.NewTextView(), CurrentReceiver: messages.Chat{Id: "123@s.whatsapp.net", Name: "Ana"}}
	pages = tview.NewPages().AddPage("main", input, true, true)
	ctx.App.SetRoot(pages, true)
	openAttachmentPicker()
	key := func(k tcell.Key, r rune) {
		if ev := globalKeys(tcell.NewEventKey(k, r, tcell.ModNone)); ev != nil {
			pages.InputHandler()(ev, func(p tview.Primitive) { ctx.App.SetFocus(p) })
		}
	}
	for _, query := range []string{"cei", "INVOICE"} {
		for _, r := range query {
			key(tcell.KeyRune, r)
		}
		key(tcell.KeyEnter, 0)
	}
	if _, page := pages.GetFrontPage(); page == nil {
		t.Fatal("missing confirmation")
	} else if _, ok := page.(*tview.Modal); !ok {
		t.Fatalf("expected confirmation, got %T", page)
	}
	key(tcell.KeyEscape, 0)
	if overlayOpen() || ctx.App.GetFocus() != input || input.GetText() != "draft" {
		t.Fatal("cancel did not restore draft and focus")
	}
	openAttachmentPicker()
	for _, query := range []string{"Receipts", "invoice"} {
		for _, r := range query {
			key(tcell.KeyRune, r)
		}
		key(tcell.KeyEnter, 0)
	}
	ctx.CurrentReceiver.Id = "456@s.whatsapp.net"
	key(tcell.KeyEnter, 0)
	if overlayOpen() || !strings.Contains(ctx.TextView.GetText(false), "chat changed") || input.GetText() != "draft" {
		t.Fatal("confirming after a chat change should cancel the send and preserve the draft")
	}

}
