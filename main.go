// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"flag"
	"fmt"

	"github.com/PalWorks/whatscli/config"
	"github.com/PalWorks/whatscli/messages"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// VERSION is set at build time with -X main.VERSION=<tag> (make build and the
// release workflow). When it is empty, appVersion falls back to the module
// version that go install records.
var VERSION string

func main() {
	// T-2: Parse --debug flag before anything else.
	debugMode := flag.Bool("debug", false, "Enable verbose WhatsApp protocol logging")
	flag.Parse()

	err := config.InitConfig()
	if err != nil {
		fmt.Printf("Failed to initialize config: %v\n", err)
		return
	}

	// Initialize the application context (replaces package-level globals)
	ctx = &AppContext{
		MouseState: true,
	}

	ctx.UiHandler = UiHandler{}
	ctx.SessionManager = &messages.SessionManager{}
	ctx.SessionManager.SetDebug(*debugMode)
	if err := ctx.SessionManager.Init(ctx.UiHandler); err != nil {
		fmt.Printf("Failed to initialize session: %v\n", err)
		return
	}

	ctx.App = tview.NewApplication()

	sideBarWidth := config.Config.Ui.ChatSidebarWidth
	gridLayout := tview.NewGrid()
	gridLayout.SetRows(1, 0, 1)
	gridLayout.SetColumns(sideBarWidth, 0, sideBarWidth)
	gridLayout.SetBorders(true)
	gridLayout.SetBackgroundColor(tcell.ColorNames[config.Config.Colors.Background])
	gridLayout.SetBordersColor(tcell.ColorNames[config.Config.Colors.Borders])

	cmdPrefix := config.Config.General.CmdPrefix
	ctx.TopBar = tview.NewTextView()
	ctx.TopBar.SetDynamicColors(true)
	ctx.TopBar.SetScrollable(false)
	ctx.TopBar.SetText(statusText(false))
	ctx.TopBar.SetBackgroundColor(tcell.ColorNames[config.Config.Colors.Background])
	hintBar := tview.NewTextView().SetDynamicColors(true).SetScrollable(false).SetTextAlign(tview.AlignRight)
	hintBar.SetText(hintText(config.Config.Keymap, cmdPrefix))
	hintBar.SetBackgroundColor(tcell.ColorNames[config.Config.Colors.Background])
	topBar := tview.NewFlex().AddItem(ctx.TopBar, 0, 1, false).AddItem(hintBar, 0, 1, false)

	ctx.TextView = tview.NewTextView().
		SetDynamicColors(true).
		SetRegions(true).
		SetWordWrap(true).
		SetChangedFunc(func() {
			ctx.App.Draw()
		})
	ctx.TextView.SetBackgroundColor(tcell.ColorNames[config.Config.Colors.Background])
	ctx.TextView.SetTextColor(tcell.ColorNames[config.Config.Colors.Text])

	PrintHelp()

	ctx.TextInput = tview.NewInputField()
	ctx.TextInput.SetBackgroundColor(tcell.ColorNames[config.Config.Colors.Background])
	ctx.TextInput.SetFieldBackgroundColor(tcell.ColorNames[config.Config.Colors.Background])
	ctx.TextInput.SetFieldTextColor(tcell.ColorNames[config.Config.Colors.InputText])
	ctx.TextInput.SetDoneFunc(EnterCommand)
	setupCommandCompletion(ctx.TextInput)
	ctx.TextInput.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		// While a command name is typed, Tab and the arrow keys belong to
		// the command drop-down (ui_complete.go), not to panels or scrolling.
		if commandListOpen() {
			switch event.Key() {
			case tcell.KeyTab, tcell.KeyUp, tcell.KeyDown, tcell.KeyPgUp, tcell.KeyPgDn:
				return event
			}
		}
		if event.Key() == tcell.KeyTab {
			if ctx.StatusTable != nil && ctx.StatusTable.GetRowCount() > 0 {
				ctx.App.SetFocus(ctx.StatusTable)
			} else {
				ctx.App.SetFocus(ctx.ChatTable)
			}
			return nil
		}
		if event.Key() == tcell.KeyDown {
			offset, _ := ctx.TextView.GetScrollOffset()
			offset += 1
			ctx.TextView.ScrollTo(offset, 0)
			return nil
		}
		if event.Key() == tcell.KeyUp {
			offset, _ := ctx.TextView.GetScrollOffset()
			offset -= 1
			ctx.TextView.ScrollTo(offset, 0)
			return nil
		}
		if event.Key() == tcell.KeyPgDn {
			offset, _ := ctx.TextView.GetScrollOffset()
			offset += 10
			ctx.TextView.ScrollTo(offset, 0)
			return nil
		}
		if event.Key() == tcell.KeyPgUp {
			offset, _ := ctx.TextView.GetScrollOffset()
			offset -= 10
			ctx.TextView.ScrollTo(offset, 0)
			return nil
		}
		return event
	})

	gridLayout.AddItem(topBar, 0, 0, 1, 4, 0, 0, false)
	gridLayout.AddItem(SetupLeftPane(), 1, 0, 2, 1, 0, 0, false)

	gridLayout.AddItem(ctx.TextView, 1, 1, 1, 3, 0, 0, false)
	attachLabel := "Attach (" + config.Config.Keymap.AttachFile + ")"
	attach := tview.NewButton(attachLabel).SetSelectedFunc(openAttachmentPicker)
	composer := tview.NewFlex().AddItem(ctx.TextInput, 0, 1, true).AddItem(attach, tview.TaggedStringWidth(attachLabel)+2, 0, false)
	gridLayout.AddItem(composer, 2, 1, 1, 3, 0, 0, false)

	pages = tview.NewPages().AddPage("main", gridLayout, true, true)
	ctx.App.SetRoot(pages, true)
	ctx.App.EnableMouse(true)
	ctx.App.SetAfterDrawFunc(drawScrollBars)
	ctx.App.SetMouseCapture(scrollBarMouse)
	ctx.App.SetFocus(ctx.TextInput)
	if err := ctx.SessionManager.StartManager(); err != nil {
		PrintError(err)
	}
	LoadShortcuts()
	ctx.App.Run()
	ctx.SessionManager.Shutdown()
}
