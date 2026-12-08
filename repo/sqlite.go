package repo

import (
	"database/sql"
	"encoding/json"
	"fmt"
	_ "time"

	"github.com/WinterSunset95/WhatsGo/domain"
	_ "github.com/mattn/go-sqlite3"
	"go.mau.fi/whatsmeow/types"
)

type SQLiteRepo struct {
	db *sql.DB
}

func NewSQLiteRepo(dbPath string) (*SQLiteRepo, error) {
	db, err := sql.Open("sqlite3", "file:"+dbPath+"?_foreign_keys=on")
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	repo := &SQLiteRepo{db: db}
	if err := repo.migrate(); err != nil {
		return nil, fmt.Errorf("failed to run migrations: %w", err)
	}
	return repo, nil
}

func (r *SQLiteRepo) migrate() error {
	schema := `
	CREATE TABLE IF NOT EXISTS contacts (
		jid TEXT PRIMARY KEY,
		full_name TEXT NOT NULL,
		push_name TEXT,
		is_group BOOLEAN NOT NULL
	);

	CREATE TABLE IF NOT EXISTS messages (
		id TEXT PRIMARY KEY,
		chat_jid TEXT NOT NULL,
		sender_jid TEXT NOT NULL,
		timestamp DATETIME NOT NULL,
		is_from_me BOOLEAN NOT NULL,
		push_name TEXT,
		text TEXT,
		reply_to_msg_id TEXT,
		reply_to_sender_jid TEXT,
		media_type TEXT,
		media_path TEXT,
		is_view_once BOOLEAN,
		status TEXT,
		reactions TEXT, -- JSON
		poll TEXT       -- JSON
	);
	
	CREATE INDEX IF NOT EXISTS idx_messages_chat_jid ON messages(chat_jid);
	`
	_, err := r.db.Exec(schema)
	return err
}

func (r *SQLiteRepo) SaveMessage(msg domain.Message) error {
	reactionsJSON, _ := json.Marshal(msg.Reactions)
	pollJSON, _ := json.Marshal(msg.Poll)

	query := `
		INSERT INTO messages (
			id, chat_jid, sender_jid, timestamp, is_from_me, push_name, text, 
			reply_to_msg_id, reply_to_sender_jid, media_type, media_path, 
			is_view_once, status, reactions, poll
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			text=excluded.text,
			status=excluded.status,
			reactions=excluded.reactions,
			poll=excluded.poll,
			media_path=excluded.media_path;
	`
	_, err := r.db.Exec(query,
		msg.ID, msg.ChatJID.String(), msg.SenderJID.String(), msg.Timestamp,
		msg.IsFromMe, msg.PushName, msg.Text, msg.ReplyToMsgID, 
		msg.ReplyToSenderJID.String(), string(msg.MediaType), msg.MediaPath, 
		msg.IsViewOnce, string(msg.Status), string(reactionsJSON), string(pollJSON),
	)
	return err
}

func (r *SQLiteRepo) GetMessages(chatJID types.JID, limit int) ([]domain.Message, error) {
	query := `
		SELECT * FROM (
			SELECT id, chat_jid, sender_jid, timestamp, is_from_me, push_name, text, 
			       reply_to_msg_id, reply_to_sender_jid, media_type, media_path, 
			       is_view_once, status, reactions, poll
			FROM messages
			WHERE chat_jid = ?
			ORDER BY timestamp DESC
			LIMIT ?
		) ORDER BY timestamp ASC;
	`
	
	rows, err := r.db.Query(query, chatJID.String(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var messages []domain.Message
	for rows.Next() {
		var msg domain.Message
		var chatJIDStr, senderJIDStr, replySenderStr, mediaTypeStr, statusStr, reactionsStr, pollStr string

		err := rows.Scan(
			&msg.ID, &chatJIDStr, &senderJIDStr, &msg.Timestamp, &msg.IsFromMe, 
			&msg.PushName, &msg.Text, &msg.ReplyToMsgID, &replySenderStr, 
			&mediaTypeStr, &msg.MediaPath, &msg.IsViewOnce, &statusStr, 
			&reactionsStr, &pollStr,
		)
		if err != nil {
			return nil, err
		}

		msg.ChatJID, _ = types.ParseJID(chatJIDStr)
		msg.SenderJID, _ = types.ParseJID(senderJIDStr)
		msg.ReplyToSenderJID, _ = types.ParseJID(replySenderStr)
		msg.MediaType = domain.MediaType(mediaTypeStr)
		msg.Status = domain.MessageStatus(statusStr)

		if reactionsStr != "" && reactionsStr != "null" {
			json.Unmarshal([]byte(reactionsStr), &msg.Reactions)
		}
		if pollStr != "" && pollStr != "null" {
			var poll domain.PollDetails
			if err := json.Unmarshal([]byte(pollStr), &poll); err == nil {
				msg.Poll = &poll
			}
		}

		messages = append(messages, msg)
	}
	return messages, nil
}

func (r *SQLiteRepo) SaveContact(contact domain.Contact) error {
	query := `
		INSERT INTO contacts (jid, full_name, push_name, is_group)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(jid) DO UPDATE SET
			full_name=excluded.full_name,
			push_name=excluded.push_name,
			is_group=excluded.is_group;
	`
	_, err := r.db.Exec(query, contact.JID.String(), contact.FullName, contact.PushName, contact.IsGroup)
	return err
}

func (r *SQLiteRepo) GetContacts() ([]domain.Contact, error) {
	query := `SELECT jid, full_name, push_name, is_group FROM contacts ORDER BY full_name ASC;`
	
	rows, err := r.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var contacts []domain.Contact
	for rows.Next() {
		var c domain.Contact
		var jidStr string
		if err := rows.Scan(&jidStr, &c.FullName, &c.PushName, &c.IsGroup); err != nil {
			return nil, err
		}
		c.JID, _ = types.ParseJID(jidStr)
		contacts = append(contacts, c)
	}
	return contacts, nil
}

// Update helpers for reactions and polls so we don't overwrite the whole row
func (r *SQLiteRepo) UpdateMessageReactions(msgID string, reactions []domain.Reaction) error {
	reactionsJSON, _ := json.Marshal(reactions)
	_, err := r.db.Exec(`UPDATE messages SET reactions = ? WHERE id = ?`, string(reactionsJSON), msgID)
	return err
}

func (r *SQLiteRepo) UpdateMessagePoll(msgID string, poll domain.PollDetails) error {
	pollJSON, _ := json.Marshal(poll)
	_, err := r.db.Exec(`UPDATE messages SET poll = ? WHERE id = ?`, string(pollJSON), msgID)
	return err
}
