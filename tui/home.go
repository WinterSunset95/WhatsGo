package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/WinterSunset95/WhatsGo/domain"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"go.mau.fi/whatsmeow/types"
)

type HomeView struct {
	ui           *AppUI
	layout       *tview.Flex
	contactsList *tview.List
	messageList  *tview.List
	searchInput  *tview.InputField
	messageInput *tview.InputField

	currentChat *types.JID
	
	// Replaces your sectionsArray integer tracking
	focusArray []tview.Primitive
	focusIndex int
}

func NewHomeView(ui *AppUI) *HomeView {
	v := &HomeView{
		ui: ui,
	}

	v.contactsList = tview.NewList().ShowSecondaryText(false)
	v.contactsList.SetBorder(true).SetTitle("Contacts")
	v.contactsList.SetHighlightFullLine(true)

	v.searchInput = tview.NewInputField().SetLabelWidth(0)
	v.searchInput.SetBorder(true).SetTitle("Search")
	v.searchInput.SetFieldBackgroundColor(tcell.ColorBlack).SetFieldTextColor(tcell.ColorWhite)

	v.messageList = tview.NewList().ShowSecondaryText(true)
	v.messageList.SetBorder(true).SetTitle("Messages")
	v.messageList.SetSelectedBackgroundColor(tcell.ColorWhite).SetSelectedTextColor(tcell.ColorBlack)

	v.messageInput = tview.NewInputField().SetLabelWidth(0)
	v.messageInput.SetBorder(true).SetTitle("Message (Ctrl+Space for multiline via external editor later)")
	v.messageInput.SetFieldBackgroundColor(tcell.ColorBlack).SetFieldTextColor(tcell.ColorWhite)

	// Build the Layout Grid
	leftFlex := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(v.contactsList, 0, 10, false).
		AddItem(v.searchInput, 3, 1, false)

	rightFlex := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(v.messageList, 0, 10, false).
		AddItem(v.messageInput, 3, 1, false)

	v.layout = tview.NewFlex().SetDirection(tview.FlexColumn).
		AddItem(leftFlex, 0, 1, false).
		AddItem(rightFlex, 0, 4, false)

	v.focusArray = []tview.Primitive{v.searchInput, v.contactsList, v.messageList, v.messageInput}
	v.focusIndex = 0

	v.setupKeybinds()
	v.loadContacts("")

	// Initial Focus
	v.ui.app.SetFocus(v.focusArray[v.focusIndex])

	return v
}

func (v *HomeView) setupKeybinds() {
	// Tab cycling intercepts the whole layout
	v.layout.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyTab {
			v.focusIndex = (v.focusIndex + 1) % len(v.focusArray)
			v.ui.app.SetFocus(v.focusArray[v.focusIndex])
			return nil // returning nil stops the event from propagating
		}
		if event.Key() == tcell.KeyEsc {
			v.ui.ShowMenu()
			return nil
		}
		return event
	})

	// Enter on Contact list loads chat
	v.contactsList.SetSelectedFunc(func(index int, mainText, secondaryText string, shortcut rune) {
		jid, err := types.ParseJID(secondaryText)
		if err == nil {
			v.currentChat = &jid
			v.messageList.SetTitle(" " + mainText + " ")
			v.LoadMessages(jid)
			
			// Auto-focus message input
			v.focusIndex = 3
			v.ui.app.SetFocus(v.messageInput)
		}
	})

	// Enter on Message input sends text
	v.messageInput.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyCtrlSpace {
			v.ui.ShowMultiline()
			return nil
		}
		if event.Key() == tcell.KeyEnter {
			text := v.messageInput.GetText()
			if text != "" && v.currentChat != nil {
				err := v.ui.client.SendTextMessage(context.Background(), *v.currentChat, text)
				if err == nil {
					v.messageInput.SetText("")
					// SendTextMessage immediately saved it to SQLite, so we just reload from DB
					v.LoadMessages(*v.currentChat) 
				}
			}
			return nil
		}
		return event
	})

	// Add KeyEsc to the layout capture:
	v.layout.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyTab {
			v.focusIndex = (v.focusIndex + 1) % len(v.focusArray)
			v.ui.app.SetFocus(v.focusArray[v.focusIndex])
			return nil 
		}
		if event.Key() == tcell.KeyEsc {
			v.ui.pages.ShowPage("Menu")
			return nil
		}
		return event
	})

	v.searchInput.SetChangedFunc(func(text string) {
		v.loadContacts(text)
	})

	v.searchInput.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEnter {
			v.focusIndex = 1
			v.ui.app.SetFocus(v.contactsList)
			return nil
		}
		return event
	})
}

func (v *HomeView) loadContacts(filter string) {
	currentIndex := v.contactsList.GetCurrentItem()
	contacts, _ := v.ui.repo.GetContacts()
	
	v.contactsList.Clear()
	filter = strings.ToLower(filter)
	
	for _, c := range contacts {
		displayName := c.FullName
		if displayName == "" { displayName = c.PushName }
		if displayName == "" { displayName = c.JID.User }
		
		if filter != "" && !strings.Contains(strings.ToLower(displayName), filter) && !strings.Contains(strings.ToLower(c.JID.String()), filter) {
			continue
		}
		v.contactsList.AddItem(displayName, c.JID.String(), 0, nil)
	}

	if currentIndex >= 0 && currentIndex < v.contactsList.GetItemCount() {
		v.contactsList.SetCurrentItem(currentIndex)
	}
}

func (v *HomeView) Reload() {
	v.loadContacts(v.searchInput.GetText())
	if v.currentChat != nil {
		v.LoadMessages(*v.currentChat)
	}
}

func (v *HomeView) LoadMessages(chatJID types.JID) {
	v.messageList.Clear()
	msgs, err := v.ui.repo.GetMessages(chatJID, 100)
	if err != nil {
		return
	}
	for _, msg := range msgs {
		v.appendMessageToList(msg)
	}
}

func (v *HomeView) appendMessageToList(msg domain.Message) {
	header := fmt.Sprintf("%s - %s", msg.PushName, msg.Timestamp.Format("15:04"))
	if msg.IsFromMe {
		header = fmt.Sprintf("Me - %s [%s]", msg.Timestamp.Format("15:04"), msg.Status)
	}
	
	content := msg.Text
	if msg.MediaType != "" {
		content = fmt.Sprintf("[%s] %s", msg.MediaType, msg.Text)
	}

	v.messageList.AddItem(header, content, 0, nil)
	
	// Auto-scroll
	if count := v.messageList.GetItemCount(); count > 0 {
		v.messageList.SetCurrentItem(count - 1)
	}
}

func (v *HomeView) ReceiveMessage(msg domain.Message) {
	// Only append to the UI if we are currently looking at this chat
	if v.currentChat != nil && msg.ChatJID.String() == v.currentChat.String() {
		v.appendMessageToList(msg)
	}
	// TODO: If it's a different chat, add a "[!]" unread marker to the contact list
}

func (v *HomeView) UpdateReceipt(msgID string, status domain.MessageStatus) {
	if v.currentChat != nil {
		// Because tview.List doesn't let us easily mutate an item by ID, 
		// the simplest robust way to show read receipts is just reloading the DB view.
		// Since the DB is on an SSD and indexed, pulling 100 rows is sub-millisecond.
		v.LoadMessages(*v.currentChat)
	}
}

