package chatwrite

import (
	"errors"
	"time"
	"unicode/utf8"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/chat/imConversations"
	"github.com/leancodebox/GooseForum/app/models/chat/imUserChatConfigs"
	"github.com/leancodebox/GooseForum/app/models/chat/messages"
	"gorm.io/gorm"
)

func Send(sender, peer uint64, content string, msgType int8) (uint64, uint64, error) {
	return send(dbconnect.Connect(), sender, peer, content, msgType)
}

func send(db *gorm.DB, sender, peer uint64, content string, msgType int8) (uint64, uint64, error) {
	preview := content
	if utf8.RuneCountInString(content) > 255 {
		preview = string([]rune(content)[:255])
	}
	msg := messages.Entity{SenderId: sender, Content: content, MsgType: msgType}
	var conflict bool
	write := func(tx *gorm.DB) error {
		touch := func() error {
			return tx.Model(&imUserChatConfigs.Entity{}).Where("user_id = ? AND peer_id = ?", sender, peer).Update("updated_at", time.Now()).Error
		}
		// SQLite needs a write first to avoid upgrading a stale read snapshot.
		sqlite := tx.Dialector.Name() == "sqlite"
		if sqlite {
			if err := touch(); err != nil {
				return err
			}
		}
		var configs []imUserChatConfigs.Entity
		if err := tx.Where("(user_id = ? AND peer_id = ?) OR (user_id = ? AND peer_id = ?)", sender, peer, peer, sender).Find(&configs).Error; err != nil {
			return err
		}
		conv := imConversations.Entity{Type: 1, LastMsgContent: preview, LastMsgTime: time.Now()}
		if len(configs) == 0 {
			if err := tx.Create(&conv).Error; err != nil {
				return err
			}
		} else {
			conv.Id = configs[0].ConvId
			if conv.Id == 0 || (len(configs) == 2 && configs[1].ConvId != conv.Id) {
				return errors.New("inconsistent conversation membership")
			}
			result := tx.Model(&conv).Updates(map[string]any{"last_msg_content": preview, "last_msg_time": conv.LastMsgTime})
			if result.Error != nil {
				return result.Error
			}
			// MySQL reports zero changed rows for an identical preview in the same second.
			if result.RowsAffected == 0 {
				if err := tx.Select("id").First(&conv).Error; err != nil {
					return err
				}
			}
		}
		// Existing sends serialize on the conversation update, not either account.
		if !sqlite && len(configs) > 0 {
			if err := touch(); err != nil {
				return err
			}
		}
		var missing []imUserChatConfigs.Entity
		for _, id := range []uint64{min(sender, peer), max(sender, peer)} {
			if len(configs) == 2 || len(configs) == 1 && configs[0].UserId == id {
				continue
			}
			cfg := imUserChatConfigs.Entity{UserId: id, PeerId: peer, ConvId: conv.Id}
			if id == peer {
				cfg.PeerId = sender
				cfg.UnreadCount = 1
			}
			missing = append(missing, cfg)
		}
		if len(missing) > 0 {
			if err := tx.Create(&missing).Error; err != nil {
				conflict = dbconnect.IsDuplicateKey(tx, err)
				return err
			}
		}
		if len(configs) == 2 || len(configs) == 1 && configs[0].UserId == peer {
			result := tx.Model(&imUserChatConfigs.Entity{}).Where("user_id = ? AND conv_id = ?", peer, conv.Id).Update("unread_count", gorm.Expr("unread_count + 1"))
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return gorm.ErrRecordNotFound
			}
		}
		msg.ConvId = conv.Id
		return tx.Create(&msg).Error
	}
	err := db.Transaction(write)
	// Concurrent first sends can race on uk_user_peer. Retry once after rollback.
	if conflict {
		err = db.Transaction(write)
	}
	if err != nil {
		return 0, 0, err
	}
	return msg.ConvId, msg.Id, nil
}

func MarkRead(reader, convID uint64) error {
	return markRead(dbconnect.Connect(), reader, convID)
}

func markRead(db *gorm.DB, reader, convID uint64) error {
	if reader == 0 || convID == 0 {
		return gorm.ErrRecordNotFound
	}
	return db.Transaction(func(tx *gorm.DB) error {
		// Send increments this same row before inserting a message. Holding it
		// until commit keeps the unread counter and the read boundary together.
		membership := tx.Model(&imUserChatConfigs.Entity{}).Where("user_id = ? AND conv_id = ? AND is_deleted = 0", reader, convID)
		result := membership.Session(&gorm.Session{}).UpdateColumn("unread_count", 0)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			if err := membership.Select("id").Take(&imUserChatConfigs.Entity{}).Error; err != nil {
				return err
			}
		}
		return tx.Model(&messages.Entity{}).Where("conv_id = ? AND sender_id != ? AND is_read = 0", convID, reader).Update("is_read", 1).Error
	})
}
