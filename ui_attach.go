// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/PalWorks/whatscli/config"
	"github.com/PalWorks/whatscli/messages"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func attachmentLabel(name string) string {
	return tview.Escape(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '�'
		}
		return r
	}, name))
}

type attachmentPicker struct {
	chat    messages.Chat
	dir     string
	entries []os.DirEntry
	search  *tview.InputField
	list    *tview.List
	panel   *tview.Flex
	status  *tview.TextView
}

func openAttachmentPicker() {
	if overlayOpen() {
		return
	}
	chat := ctx.CurrentReceiver
	if chat.Id == "" || chat.Id == messages.STATUSSUFFIX {
		PrintText("Open a chat to attach a file.")
		return
	}
	if ctx.pasteInProgress || ctx.pastedImage != nil {
		PrintText("Finish or discard the clipboard paste first.")
		return
	}
	p := &attachmentPicker{
		chat:   chat,
		search: tview.NewInputField().SetLabel("Filter: "),
		list:   tview.NewList().ShowSecondaryText(false),
		status: tview.NewTextView(),
	}
	focus := func(widget tview.Primitive) { ctx.App.SetFocus(widget) }
	cancel := tview.NewButton("Cancel (Esc)").SetSelectedFunc(closeOverlay)
	p.panel = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(p.search, 1, 0, true).AddItem(p.list, 0, 1, false).
		AddItem(p.status, 1, 0, false).AddItem(cancel, 1, 0, false)
	p.panel.SetBorder(true)
	p.search.SetChangedFunc(p.filter)
	p.search.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		switch ev.Key() {
		case tcell.KeyUp, tcell.KeyDown, tcell.KeyPgUp, tcell.KeyPgDn, tcell.KeyEnter:
			if p.list.GetItemCount() > 0 {
				p.list.InputHandler()(ev, focus)
			}
			return nil
		}
		return ev
	})
	p.list.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		switch ev.Key() {
		case tcell.KeyRune, tcell.KeyBackspace, tcell.KeyBackspace2:
			ctx.App.SetFocus(p.search)
			p.search.InputHandler()(ev, focus)
			return nil
		}
		return ev
	})
	if !p.openDir(config.Config.General.DownloadPath) && !p.openDir(config.GetHomeDir()) && !p.openDir(".") {
		PrintText("Could not open a starting folder.")
		return
	}
	overlayFocus = ctx.TextInput
	overlayName = "attach"
	pages.AddAndSwitchToPage("attach", p.panel, true)
	ctx.App.SetFocus(p.search)
}

func (p *attachmentPicker) openDir(path string) bool {
	dir, err := filepath.Abs(path)
	if err == nil {
		var entries []os.DirEntry
		entries, err = os.ReadDir(dir)
		if err == nil {
			p.dir, p.entries = dir, entries
			p.panel.SetTitle(" Attach file | " + attachmentLabel(dir) + " ")
			if p.search.GetText() == "" {
				p.filter("")
			} else {
				p.search.SetText("")
			}
			return true
		}
	}
	p.status.SetText(fmt.Sprintf("Cannot open folder: %v", err))
	return false
}

func (p *attachmentPicker) filter(query string) {
	p.list.Clear()
	parent := filepath.Dir(p.dir)
	if query == "" && parent != p.dir {
		p.list.AddItem("../", "", 0, func() { p.openDir(parent) })
	}
	query = strings.ToLower(query)
	for _, entry := range p.entries {
		if !strings.Contains(strings.ToLower(entry.Name()), query) {
			continue
		}
		path := filepath.Join(p.dir, entry.Name())
		name := attachmentLabel(entry.Name())
		if entry.IsDir() {
			p.list.AddItem(name+"/", "", 0, func() { p.openDir(path) })
		} else if entry.Type().IsRegular() {
			p.list.AddItem(name, "", 0, func() { p.confirm(path) })
		}
	}
	hint := "Type to filter   ↑/↓ to select   Enter to open"
	if p.list.GetItemCount() == 0 {
		hint = "No matching files or folders"
	}
	p.status.SetText(hint)
}

func (p *attachmentPicker) confirm(path string) {
	name := p.chat.Name
	if name == "" {
		name = p.chat.Id
	}
	modal := tview.NewModal().SetText(attachmentLabel(filepath.Base(path)) + " → " + attachmentLabel(name)).
		AddButtons([]string{"Send", "Cancel"}).
		SetDoneFunc(func(index int, _ string) {
			closeOverlay()
			if index != 0 {
				return
			}
			if ctx.CurrentReceiver.Id != p.chat.Id {
				PrintText("Attachment cancelled because the chat changed.")
				return
			}
			ctx.SessionManager.SendAttachment(p.chat.Id, path)
		})
	pages.AddPage("attach", modal, true, true)
	ctx.App.SetFocus(modal)
}
