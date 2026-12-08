package domain

import (
	"time"

	"go.mau.fi/whatsmeow/types"
)

// MessageStatus represents the delivery/read state of an outgoing message.
type MessageStatus string

const (
	StatusPending   MessageStatus = "PENDING"
	StatusSent      MessageStatus = "SENT"
	StatusDelivered MessageStatus = "DELIVERED"
	StatusRead      MessageStatus = "READ"
	StatusPlayed    MessageStatus = "PLAYED" // For voice notes
	StatusError     MessageStatus = "ERROR"
)

// MediaType represents the type of attachment.
type MediaType string

const (
	MediaTypeNone     MediaType = ""
	MediaTypeImage    MediaType = "IMAGE"
	MediaTypeVideo    MediaType = "VIDEO"
	MediaTypeAudio    MediaType = "AUDIO" 
	MediaTypeDocument MediaType = "DOCUMENT"
	MediaTypeSticker  MediaType = "STICKER"
	MediaTypeGIF      MediaType = "GIF" // Video with gifPlayback=true
)

// Contact represents a user or group.
type Contact struct {
	JID       types.JID
	FullName  string
	PushName  string // The name they set on their WhatsApp profile
	IsGroup   bool
}

// Message is the flattened, unified representation of any WhatsApp message.
type Message struct {
	ID        string
	ChatJID   types.JID
	SenderJID types.JID
	Timestamp time.Time
	IsFromMe  bool

	// Sender Info
	// PushName is provided by the message event. SavedName can be populated 
	// by the Repository via a JOIN on the contacts table.
	PushName  string 
	SavedName string 

	// 1. Text (Caption if media, text if normal message)
	Text string

	// 2 & 3. Replies
	ReplyToMsgID    string    // ID of the message being replied to (empty if none)
	ReplyToSenderJID types.JID 

	// 4. Reactions
	// When someone reacts, we update this slice in the database.
	Reactions []Reaction 

	// 5. Media & View Once
	MediaType  MediaType
	MediaPath  string
	IsViewOnce bool

	// 6. Polls
	// If this is nil, it's not a poll message.
	Poll *PollDetails

	// Status (mostly useful for your outgoing messages)
	Status MessageStatus
}

type Reaction struct {
	SenderJID types.JID
	Emoji     string
}

type PollDetails struct {
	Question string
	Options  []PollOption
}

type PollOption struct {
	Name      string
	VoteCount int
	VotedByMe bool
}

// Repository defines how the app talks to the database.
type Repository interface {
	SaveMessage(msg Message) error
	GetMessages(chatJID types.JID, limit int) ([]Message, error)
	
	// We'll need a method to append a reaction or update a poll vote quickly
	UpdateMessageReactions(msgID string, reactions []Reaction) error
	UpdateMessagePoll(msgID string, poll PollDetails) error

	SaveContact(contact Contact) error
	GetContacts() ([]Contact, error)
}
