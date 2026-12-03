package uploader

import (
	"sync"

	"github.com/gotd/td/tg"
)

// SentMessage is a message that Telegram accepted after an upload.
type SentMessage struct {
	// ChatID is written like the Bot API does it: the user's ID for private
	// chats and Saved Messages, -100... for channels and supergroups.
	ChatID    int64
	MessageID int
	// TopicID is 0 when the file was not sent into a topic.
	TopicID int
}

var (
	sentMu   sync.Mutex
	sentList []SentMessage
)

// recordSent saves the chat and message IDs found in Telegram's reply.
func recordSent(updates tg.UpdatesClass, topic int) {
	var list []tg.UpdateClass
	switch u := updates.(type) {
	case *tg.Updates:
		list = u.Updates
	case *tg.UpdatesCombined:
		list = u.Updates
	default:
		return
	}

	sentMu.Lock()
	defer sentMu.Unlock()

	for _, upd := range list {
		var msg tg.MessageClass
		switch m := upd.(type) {
		case *tg.UpdateNewMessage:
			msg = m.Message
		case *tg.UpdateNewChannelMessage:
			msg = m.Message
		default:
			continue
		}

		message, ok := msg.(*tg.Message)
		if !ok {
			continue
		}

		sentList = append(sentList, SentMessage{
			ChatID:    botAPIChatID(message.PeerID),
			MessageID: message.ID,
			TopicID:   topic,
		})
	}
}

// TakeSent returns everything recorded so far and clears the list.
func TakeSent() []SentMessage {
	sentMu.Lock()
	defer sentMu.Unlock()

	out := sentList
	sentList = nil
	return out
}

func botAPIChatID(peer tg.PeerClass) int64 {
	switch p := peer.(type) {
	case *tg.PeerUser:
		return p.UserID
	case *tg.PeerChat:
		return -p.ChatID
	case *tg.PeerChannel:
		return -1000000000000 - p.ChannelID
	}
	return 0
}
