package telegram

import (
	"context"
	"errors"
	"fmt"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
)

type replyMessageInvoker interface {
	topicByIDInvoker
	ChannelsGetMessages(context.Context, *tg.ChannelsGetMessagesRequest) (tg.MessagesMessagesClass, error)
	MessagesGetMessages(context.Context, []tg.InputMessageClass) (tg.MessagesMessagesClass, error)
}

// ResolveReplyMessage binds a readable message in the resolved dialog. In a
// forum, the message determines the topic and an explicit topic must match.
func ResolveReplyMessage(ctx context.Context, c *telegram.Client, target *ReplyTarget, messageID, topicID int) (*ReplyTarget, error) {
	return replyMessageWith(ctx, c.API(), target, messageID, topicID)
}

func replyMessageWith(ctx context.Context, api replyMessageInvoker, target *ReplyTarget, messageID, topicID int) (*ReplyTarget, error) {
	if target == nil || target.Peer == nil || messageID <= 0 {
		return nil, errors.New("reply peer and positive message id required")
	}
	msg, err := fetchReplyMessage(ctx, api, target.Peer, messageID)
	if err != nil {
		return nil, err
	}
	out := *target
	out.ReplyToMessageID = messageID
	err = requireForum(ctx, api, target.Ref, target.Peer)
	if errors.Is(err, ErrNotAForum) && topicID == 0 {
		return &out, nil
	}
	if err != nil {
		return nil, err
	}
	actualTopic := forumReplyMessageTopic(msg)
	if actualTopic <= 0 {
		return nil, errors.New("could not determine the reply message's forum topic")
	}
	if topicID != 0 && topicID != actualTopic {
		return nil, fmt.Errorf("reply message is in topic %d, but topic_id is %d", actualTopic, topicID)
	}
	topic, err := lookupForumTopic(ctx, api, target.Peer, actualTopic)
	if err != nil {
		return nil, err
	}
	if topic.Closed {
		return nil, ErrTopicClosed
	}
	out.TopicID, out.TopicTitle = topic.ID, topic.Title
	return &out, nil
}

func fetchReplyMessage(ctx context.Context, api replyMessageInvoker, peer tg.InputPeerClass, messageID int) (tg.NotEmptyMessage, error) {
	ids := []tg.InputMessageClass{&tg.InputMessageID{ID: messageID}}
	var response tg.MessagesMessagesClass
	var err error
	if ch, ok := peer.(*tg.InputPeerChannel); ok {
		response, err = api.ChannelsGetMessages(ctx, &tg.ChannelsGetMessagesRequest{
			Channel: &tg.InputChannel{ChannelID: ch.ChannelID, AccessHash: ch.AccessHash},
			ID:      ids,
		})
	} else {
		response, err = api.MessagesGetMessages(ctx, ids)
	}
	if err != nil {
		return nil, fmt.Errorf("read reply message %d: %w", messageID, err)
	}
	if response != nil {
		if result, ok := response.AsModified(); ok {
			for _, item := range result.GetMessages() {
				msg, ok := item.AsNotEmpty()
				// For users and basic groups the lookup is account-wide.
				if ok && msg.GetID() == messageID && samePeer(peer, msg.GetPeerID()) {
					return msg, nil
				}
			}
		}
	}
	return nil, fmt.Errorf("reply message %d is missing or unreadable in this conversation", messageID)
}

func forumReplyMessageTopic(msg tg.NotEmptyMessage) int {
	if service, ok := msg.(*tg.MessageService); ok {
		if _, created := service.Action.(*tg.MessageActionTopicCreate); created {
			return service.ID
		}
	}
	header, _ := msg.GetReplyTo()
	if reply, ok := header.(*tg.MessageReplyHeader); ok && reply.ForumTopic {
		if top, ok := reply.GetReplyToTopID(); ok {
			return top
		}
		parent, _ := reply.GetReplyToMsgID()
		return parent
	}
	return generalTopicID
}
