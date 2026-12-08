package tui

import (
	"context"
	"github.com/WinterSunset95/WhatsGo/client"
	"github.com/WinterSunset95/WhatsGo/domain"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type AppUI struct {
	app    *tview.Application
	pages  *tview.Pages
	client *client.WhatsAppClient
	repo   domain.Repository

	home     *HomeView
	explorer *ExplorerView
	qrBox *tview.TextView
	menuModal *tview.Modal
	multiLine *tview.TextArea
}

func NewAppUI(waClient *client.WhatsAppClient, repository domain.Repository) *AppUI {
	tviewApp := tview.NewApplication()
	pages := tview.NewPages()

	ui := &AppUI{
		app:    tviewApp,
		pages:  pages,
		client: waClient,
		repo:   repository,
	}

	ui.home = NewHomeView(ui)
	ui.explorer = NewExplorerView(ui)
	
	// Create the QR Box with ANSI color support
	ui.qrBox = tview.NewTextView().SetDynamicColors(true).SetTextAlign(tview.AlignCenter)
	ui.qrBox.SetBorder(true).SetTitle("Scan to Login (Press Ctrl+C to cancel)")

	ui.explorer.OnCancel = func() {
		ui.pages.SwitchToPage("Home")
		ui.app.SetFocus(ui.home.layout)
	}
	ui.explorer.OnSelect = func(filePath string) {
		ui.pages.SwitchToPage("Home")
		ui.app.SetFocus(ui.home.layout)
	}
	// The ESC Menu
	ui.menuModal = tview.NewModal().
		SetText("WhatsGo Menu").
		AddButtons([]string{"Send Media", "Logout", "Cancel"}).
		SetDoneFunc(func(buttonIndex int, buttonLabel string) {
			ui.pages.HidePage("Menu")
			if buttonLabel == "Send Media" {
				ui.ShowExplorer()
			} else if buttonLabel == "Logout" {
				ui.client.Disconnect() // Add this wrapper method to WhatsAppClient if it doesn't exist
				ui.app.Stop()
			} else {
				ui.app.SetFocus(ui.home.layout)
			}
		})

	// The Multiline Editor
	ui.multiLine = tview.NewTextArea()
	ui.multiLine.SetBorder(true).SetTitle("Multiline Message (Ctrl+Space to Send, Esc to Cancel)")
	ui.multiLine.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyCtrlSpace {
			text := ui.multiLine.GetText()
			if text != "" && ui.home.currentChat != nil {
				// Send and reload
				ui.client.SendTextMessage(context.Background(), *ui.home.currentChat, text)
				ui.multiLine.SetText("", true)
				ui.home.LoadMessages(*ui.home.currentChat)
			}
			ui.pages.HidePage("Multiline")
			ui.app.SetFocus(ui.home.messageInput)
			return nil
		}
		if event.Key() == tcell.KeyEsc {
			ui.pages.HidePage("Multiline")
			ui.app.SetFocus(ui.home.messageInput)
			return nil
		}
		return event
	})

	pages.AddPage("Menu", ui.menuModal, true, false)
	pages.AddPage("Multiline", ui.multiLine, true, false)
	pages.AddPage("Home", ui.home.layout, true, true)
	pages.AddPage("Explorer", ui.explorer.layout, true, false)
	pages.AddPage("QR", ui.qrBox, true, false) // Hidden by default

	tviewApp.SetRoot(pages, true).EnableMouse(true)
	ui.client.OnNewMessage = ui.handleNewMessage
	ui.client.OnReceipt = ui.handleReceipt
	ui.client.OnHistorySync = ui.handleHistorySync

	return ui
}

// ShowQR updates the ANSI text and forces the UI to the QR page
func (ui *AppUI) ShowQR(qrAnsi string) {
	ui.app.QueueUpdateDraw(func() {
		ui.qrBox.SetText(qrAnsi)
		ui.pages.SwitchToPage("QR")
	})
}

// HideQR returns the UI to the main chat view
func (ui *AppUI) HideQR() {
	ui.app.QueueUpdateDraw(func() {
		ui.pages.SwitchToPage("Home")
		ui.app.SetFocus(ui.home.layout)
	})
}

func (ui *AppUI) ShowExplorer() {
	ui.pages.SwitchToPage("Explorer")
	ui.app.SetFocus(ui.explorer.layout)
}

func (ui *AppUI) Run() error {
	return ui.app.Run()
}

// handleNewMessage is called by the client goroutine.
// QueueUpdateDraw forces the UI update to happen on the main thread safely.
func (ui *AppUI) handleNewMessage(msg domain.Message) {
	ui.app.QueueUpdateDraw(func() {
		ui.home.ReceiveMessage(msg)
	})
}

// handleReceipt is called by the client goroutine.
func (ui *AppUI) handleReceipt(msgID string, status domain.MessageStatus) {
	ui.app.QueueUpdateDraw(func() {
		ui.home.UpdateReceipt(msgID, status)
	})
}

func (ui *AppUI) handleHistorySync() {
	// Wrap it in QueueUpdateDraw so it safely mutates the UI on the main thread
	ui.app.QueueUpdateDraw(func() {
		ui.home.Reload()
	})
}

func (ui *AppUI) ShowMenu() {
	ui.pages.ShowPage("Menu")
	ui.app.SetFocus(ui.menuModal)
}

func (ui *AppUI) ShowMultiline() {
	ui.pages.ShowPage("Multiline")
	ui.app.SetFocus(ui.multiLine)
}
