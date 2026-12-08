package client

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/WinterSunset95/WhatsGo/domain"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
)

// FileLogger implements whatsmeow's waLog.Logger interface
type FileLogger struct {
	*log.Logger
	module string
}

func (f FileLogger) Errorf(msg string, args ...interface{}) { f.Printf("[ERROR] "+f.module+": "+msg+"\n", args...) }
func (f FileLogger) Warnf(msg string, args ...interface{})  { f.Printf("[WARN] "+f.module+": "+msg+"\n", args...) }
func (f FileLogger) Infof(msg string, args ...interface{})  { f.Printf("[INFO] "+f.module+": "+msg+"\n", args...) }
func (f FileLogger) Debugf(msg string, args ...interface{}) { f.Printf("[DEBUG] "+f.module+": "+msg+"\n", args...) }
func (f FileLogger) Sub(module string) waLog.Logger         { return FileLogger{f.Logger, f.module + "/" + module} }

type WhatsAppClient struct {
	waClient *whatsmeow.Client
	repo     domain.Repository

	OnQR         func(qrCode string)
	OnNewMessage func(msg domain.Message)
	OnReceipt    func(msgID string, status domain.MessageStatus)
	OnHistorySync func()
}

func NewWhatsAppClient(deviceDBPath string, repo domain.Repository) (*WhatsAppClient, error) {
	homeDir, _ := os.UserHomeDir()
	logPath := filepath.Join(homeDir, ".whatsgo", "logs", "whatsmeow.log")
	
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		return nil, fmt.Errorf("failed to open log file: %w", err)
	}

	stdLog := log.New(logFile, "", log.LstdFlags)
	dbLog := FileLogger{stdLog, "Database"}
	clientLog := FileLogger{stdLog, "Client"}

	ctx := context.Background()
	container, err := sqlstore.New(ctx, "sqlite3", "file:"+deviceDBPath+"?_foreign_keys=on", dbLog)
	if err != nil {
		return nil, fmt.Errorf("failed to init whatsmeow store: %w", err)
	}

	deviceStore, err := container.GetFirstDevice(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get device store: %w", err)
	}

	waCli := whatsmeow.NewClient(deviceStore, clientLog)
	
	client := &WhatsAppClient{
		waClient: waCli,
		repo:     repo,
	}

	waCli.AddEventHandler(client.eventHandler)

	return client, nil
}

func (c *WhatsAppClient) Connect() error {
	if c.waClient.Store.ID == nil {
		qrChan, _ := c.waClient.GetQRChannel(context.Background())
		err := c.waClient.Connect()
		if err != nil {
			return err
		}
		for evt := range qrChan {
			if evt.Event == "code" && c.OnQR != nil {
				c.OnQR(evt.Code) 
			}
		}
	} else {
		err := c.waClient.Connect()
		if err != nil {
			return err
		}
	}
	return nil
}

func (c *WhatsAppClient) Disconnect() {
	c.waClient.Disconnect()
}

func (c *WhatsAppClient) eventHandler(evt interface{}) {
	switch v := evt.(type) {
	case *events.Message:
		if v.Info.Chat.Server == "broadcast" {
			return
		}

		if react := v.Message.GetReactionMessage(); react != nil {
			targetMsgID := react.GetKey().GetID()
			emoji := react.GetText()
			_ = targetMsgID
			_ = emoji
			return
		}

		msg := c.parseMessageEvent(v)
		
		err := c.repo.SaveMessage(msg)
		if err != nil {
			fmt.Printf("Error saving message %s: %v\n", msg.ID, err)
		}

		if c.OnNewMessage != nil {
			c.OnNewMessage(msg)
		}

	case *events.Receipt:
		var status domain.MessageStatus
		switch v.Type {
		case types.ReceiptTypeDelivered:
			status = domain.StatusDelivered
		case types.ReceiptTypeRead, types.ReceiptTypeReadSelf:
			status = domain.StatusRead
		case types.ReceiptTypePlayed:
			status = domain.StatusPlayed
		default:
			return 
		}

		for _, msgID := range v.MessageIDs {
			if c.OnReceipt != nil {
				c.OnReceipt(msgID, status)
			}
		}

	case *events.HistorySync:
		for _, conv := range v.Data.GetConversations() {
			chatJID, _ := types.ParseJID(conv.GetID())

			if name := conv.GetName(); name != "" {
				c.repo.SaveContact(domain.Contact{
					JID:      chatJID,
					FullName: name,
					IsGroup:  chatJID.Server == types.GroupServer,
				})
			}

			for _, histSyncMsg := range conv.GetMessages() {
				histMsg := histSyncMsg.GetMessage()
				key := histMsg.GetKey()
				if key == nil || histMsg.Message == nil {
					continue
				}

				// Explicitly assigning MessageSource separately for Go < 1.27
				parsedMsg := c.parseMessageEvent(&events.Message{
					Info: types.MessageInfo{
						MessageSource: types.MessageSource{
							Chat:     chatJID,
							Sender:   chatJID,
							IsFromMe: key.GetFromMe(),
						},
						ID:        key.GetID(),
						Timestamp: time.Unix(int64(histMsg.GetMessageTimestamp()), 0),
					},
					Message: histMsg.Message,
				})

				c.repo.SaveMessage(parsedMsg)
			}
		}
		if c.OnHistorySync != nil {
			c.OnHistorySync()
		}
	}
}

func (c *WhatsAppClient) parseMessageEvent(evt *events.Message) domain.Message {
	msg := domain.Message{
		ID:        evt.Info.ID,
		ChatJID:   evt.Info.Chat,
		SenderJID: evt.Info.Sender,
		Timestamp: evt.Info.Timestamp,
		IsFromMe:  evt.Info.IsFromMe,
		PushName:  evt.Info.PushName,
		Status:    domain.StatusSent,
	}

	if conv := evt.Message.GetConversation(); conv != "" {
		msg.Text = conv
	}

	if ext := evt.Message.GetExtendedTextMessage(); ext != nil {
		msg.Text = ext.GetText()
		
		if ctx := ext.GetContextInfo(); ctx != nil && ctx.StanzaID != nil {
			msg.ReplyToMsgID = *ctx.StanzaID
			if ctx.Participant != nil {
				msg.ReplyToSenderJID, _ = types.ParseJID(*ctx.Participant)
			}
		}
	}

	if img := evt.Message.GetImageMessage(); img != nil {
		msg.MediaType = domain.MediaTypeImage
		msg.Text = img.GetCaption()
		msg.IsViewOnce = img.GetViewOnce()
	} else if vid := evt.Message.GetVideoMessage(); vid != nil {
		if vid.GetGifPlayback() {
			msg.MediaType = domain.MediaTypeGIF
		} else {
			msg.MediaType = domain.MediaTypeVideo
		}
		msg.Text = vid.GetCaption()
		msg.IsViewOnce = vid.GetViewOnce()
	} else if doc := evt.Message.GetDocumentMessage(); doc != nil {
		msg.MediaType = domain.MediaTypeDocument
		msg.Text = doc.GetTitle() 
	} else if stc := evt.Message.GetStickerMessage(); stc != nil {
		msg.MediaType = domain.MediaTypeSticker
	}

	if poll := evt.Message.GetPollCreationMessage(); poll != nil {
		msg.Poll = &domain.PollDetails{
			Question: poll.GetName(),
			Options:  make([]domain.PollOption, 0),
		}
		for _, opt := range poll.GetOptions() {
			msg.Poll.Options = append(msg.Poll.Options, domain.PollOption{
				Name:      opt.GetOptionName(),
				VoteCount: 0,
			})
		}
	}

	return msg
}

func (c *WhatsAppClient) SendTextMessage(ctx context.Context, chatJID types.JID, text string) error {
	resp, err := c.waClient.SendMessage(ctx, chatJID, &waE2E.Message{
		Conversation: proto.String(text),
	})
	if err != nil {
		return err
	}

	msg := domain.Message{
		ID:        resp.ID,
		ChatJID:   chatJID,
		SenderJID: *c.waClient.Store.ID,
		Timestamp: resp.Timestamp,
		IsFromMe:  true,
		Text:      text,
		Status:    domain.StatusSent,
	}
	return c.repo.SaveMessage(msg)
}

func (c *WhatsAppClient) SyncContacts() {
	contacts, err := c.waClient.Store.Contacts.GetAllContacts(context.Background())
	if err == nil {
		for jid, info := range contacts {
			c.repo.SaveContact(domain.Contact{
				JID:      jid,
				FullName: info.FullName,
				PushName: info.PushName,
				IsGroup:  false,
			})
		}
	}
	
	groups, err := c.waClient.GetJoinedGroups(context.Background())
	if err == nil {
		for _, g := range groups {
			c.repo.SaveContact(domain.Contact{
				JID:      g.JID,
				FullName: g.Name,
				IsGroup:  true,
			})
		}
	}
	
	// Force the UI to refresh after saving
	if c.OnHistorySync != nil {
		c.OnHistorySync()
	}
}
