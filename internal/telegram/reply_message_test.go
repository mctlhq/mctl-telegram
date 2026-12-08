package telegram

import (
	"context"
	"errors"
	"testing"

	"github.com/gotd/td/tg"
)

type replyMessageFake struct {
	fakeTopics
	message    tg.MessageClass
	readErr    error
	channelReq *tg.ChannelsGetMessagesRequest
	sent       *tg.MessagesSendMessageRequest
}

func (f *replyMessageFake) MessagesGetMessages(context.Context, []tg.InputMessageClass) (tg.MessagesMessagesClass, error) {
	return &tg.MessagesMessages{Messages: []tg.MessageClass{f.message}}, f.readErr
}

func (f *replyMessageFake) ChannelsGetMessages(ctx context.Context, req *tg.ChannelsGetMessagesRequest) (tg.MessagesMessagesClass, error) {
	f.channelReq = req
	return f.MessagesGetMessages(ctx, req.ID)
}

func (f *replyMessageFake) MessagesSendMessage(_ context.Context, req *tg.MessagesSendMessageRequest) (tg.UpdatesClass, error) {
	f.sent = req
	return &tg.UpdateShortSentMessage{ID: 99}, nil
}

func TestReplyMessageSamePeerOrRefuse(t *testing.T) {
	ctx := context.Background()
	alice := &ReplyTarget{Peer: &tg.InputPeerUser{UserID: 7001}, Ref: "user:7001"}
	msg := &tg.Message{ID: 42, PeerID: &tg.PeerUser{UserID: 7001}}
	f := &replyMessageFake{message: msg}
	bound, err := replyMessageWith(ctx, f, alice, 42, 0)
	if err != nil || bound.ReplyToMessageID != 42 || alice.ReplyToMessageID != 0 {
		t.Fatalf("bound = %+v, err = %v", bound, err)
	}
	for _, tc := range []struct {
		name    string
		message tg.MessageClass
		readErr error
	}{
		{name: "wrong peer", message: &tg.Message{ID: 42, PeerID: &tg.PeerUser{UserID: 7002}}},
		{name: "wrong id", message: &tg.Message{ID: 99, PeerID: msg.PeerID}},
		{name: "deleted", message: &tg.MessageEmpty{ID: 42}},
		{name: "lookup failed", message: msg, readErr: errors.New("network down")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &replyMessageFake{message: tc.message, readErr: tc.readErr}
			if target, err := replyMessageWith(ctx, f, alice, 42, 0); err == nil || target != nil {
				t.Fatalf("draft check: target = %+v, err = %v", target, err)
			}
			if _, err := sendReplyWith(ctx, f, bound, "hi", 0); err == nil || f.sent != nil {
				t.Fatalf("send check: err = %v, send = %+v", err, f.sent)
			}
		})
	}
}

func TestReplyMessageForumTopic(t *testing.T) {
	ctx := context.Background()
	peer := &tg.PeerChannel{ChannelID: forum.ChannelID}
	header := &tg.MessageReplyHeader{ForumTopic: true}
	header.SetReplyToMsgID(99)
	header.SetReplyToTopID(12)
	msg := &tg.Message{ID: 42, PeerID: peer}
	msg.SetReplyTo(header)
	for _, tc := range []struct {
		name           string
		message        tg.MessageClass
		wantTopic      int
		wantTopPresent bool
	}{
		{"nested reply", msg, 12, true},
		{"topic opener", &tg.MessageService{ID: 12, PeerID: peer, Action: &tg.MessageActionTopicCreate{}}, 12, false},
		{"General", &tg.Message{ID: 42, PeerID: peer}, generalTopicID, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &replyMessageFake{
				fakeTopics: fakeTopics{topics: &tg.MessagesForumTopics{Topics: []tg.ForumTopicClass{
					&tg.ForumTopic{ID: tc.wantTopic},
				}}},
				message: tc.message,
			}
			id := tc.message.GetID()
			bound, err := replyMessageWith(ctx, f, forumTarget(), id, 0)
			if err != nil || bound.TopicID != tc.wantTopic || bound.ReplyToMessageID != id {
				t.Fatalf("bound = %+v, err = %v", bound, err)
			}
			if req := f.channelReq; req.Channel.(*tg.InputChannel).ChannelID != forum.ChannelID || req.ID[0].(*tg.InputMessageID).ID != id {
				t.Fatalf("message lookup = %+v", req)
			}
			if _, err := replyMessageWith(ctx, f, forumTarget(), id, 13); err == nil {
				t.Fatal("accepted a conflicting topic_id")
			}
			if _, err := sendReplyWith(ctx, f, bound, "hi", 0); err != nil {
				t.Fatal(err)
			}
			reply, ok := f.sent.ReplyTo.(*tg.InputReplyToMessage)
			if !ok || reply.ReplyToMsgID != id {
				t.Fatalf("reply_to = %+v", f.sent.ReplyTo)
			}
			if top, present := reply.GetTopMsgID(); present != tc.wantTopPresent || (present && top != tc.wantTopic) {
				t.Fatalf("top_msg_id = %d/%t, topic = %d", top, present, tc.wantTopic)
			}
		})
	}
}

func TestReplyMessageClosedTopicAndNonForum(t *testing.T) {
	ctx := context.Background()
	peer := &tg.PeerChannel{ChannelID: forum.ChannelID}
	f := &replyMessageFake{
		fakeTopics: fakeTopics{topics: &tg.MessagesForumTopics{Topics: []tg.ForumTopicClass{
			&tg.ForumTopic{ID: generalTopicID, Closed: true},
		}}},
		message: &tg.Message{ID: 42, PeerID: peer},
	}
	if _, err := replyMessageWith(ctx, f, forumTarget(), 42, 0); !errors.Is(err, ErrTopicClosed) {
		t.Fatalf("closed topic at draft: %v", err)
	}
	bound := *forumTarget()
	bound.ReplyToMessageID, bound.TopicID = 42, generalTopicID
	if _, err := sendReplyWith(ctx, f, &bound, "hi", 0); !errors.Is(err, ErrTopicClosed) || f.sent != nil {
		t.Fatalf("closed topic at send: %v, sent %+v", err, f.sent)
	}
}
