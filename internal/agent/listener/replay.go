package listener

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/gotd/td/tg"

	"github.com/mctlhq/mctl-telegram/internal/agent/control"
	"github.com/mctlhq/mctl-telegram/internal/db"
)

// Telegram hands a listener everything past its stored watermark: switching
// an install on, or coming back after an outage, delivers old messages and
// old Saved Messages commands as if they had just arrived (#1647). The rules
// here decide which of them are still allowed to act.

const (
	// maxUpdateAge is how old an update may be and still start a job or run
	// a command. It is long enough to answer what arrived during an outage
	// and short enough that nobody gets a reply to last week's message.
	maxUpdateAge = 24 * time.Hour
	// historyCheckTimeout bounds the history read made from inside the
	// update handler, so a stuck RPC cannot stall the update loop.
	historyCheckTimeout = 10 * time.Second
)

// Why an update is a replay.
const (
	replayUndated         = "no send time"
	replayBeforeListening = "sent before listening was enabled"
	replayTooOld          = "older than the replay limit"
)

// replayReason reports why an update must not start new work, or "" when it
// is current. enabledAt is zero when the moment listening began is not
// recorded; the age limit applies regardless.
func replayReason(ex Extracted, enabledAt, now time.Time) string {
	if ex.SentAt.IsZero() {
		return replayUndated
	}
	// Telegram dates have second resolution.
	if !enabledAt.IsZero() && ex.SentAt.Before(enabledAt.Truncate(time.Second)) {
		return replayBeforeListening
	}
	latest := ex.SentAt
	if ex.EditedAt.After(latest) {
		latest = ex.EditedAt
	}
	if now.Sub(latest) > maxUpdateAge {
		return replayTooOld
	}
	return ""
}

// onlyRestricts reports a command that can only make the agent do less.
// Running one late is safe; dropping one would leave the agent acting
// against what the owner asked for.
func onlyRestricts(text string) bool {
	cmd, err := control.ParseCommand(text)
	if err != nil {
		return false
	}
	switch cmd.Type {
	case control.CmdPause, control.CmdTakeover, control.CmdReject:
		return true
	}
	return false
}

// skipReplayed reports an inbound message or saved command that must be
// dropped as a replay. Owner outgoing messages are never dropped: all they
// do is pause the agent in that chat.
func (l *Listener) skipReplayed(ctx context.Context, acct *account, ex Extracted) (bool, error) {
	switch ex.Event.Kind {
	case db.EventKindPrivateMessage, db.EventKindMessageEdit, db.EventKindSavedCommand:
	default:
		return false, nil
	}
	var enabledAt time.Time
	profile, err := l.Store.GetAgentProfile(ctx, acct.userID)
	switch {
	case err == nil:
		enabledAt = profile.ListenerEnabledAt
	case !errors.Is(err, db.ErrAgentProfileNotFound):
		return false, fmt.Errorf("load profile for replay check: %w", err)
	}
	reason := replayReason(ex, enabledAt, time.Now())
	if reason == "" {
		return false, nil
	}
	switch ex.Event.Kind {
	case db.EventKindSavedCommand:
		if reason == replayTooOld && onlyRestricts(ex.SavedCommandText) {
			return false, nil
		}
		// Info: the owner typed it and nothing will answer.
		slog.Info("agent listener: old saved command not run", "user_id", acct.userID, "message_id", ex.Event.MessageID, "reason", reason)
		return true, nil
	case db.EventKindMessageEdit:
		if err := l.withdrawForSkippedEdit(ctx, acct, ex); err != nil {
			return false, err
		}
	}
	slog.Debug("agent listener: old message ignored", "user_id", acct.userID, "message_id", ex.Event.MessageID, "reason", reason)
	return true, nil
}

// withdrawForSkippedEdit still denies a draft built from a message whose
// edit is too old to be answered: the draft no longer matches the text.
func (l *Listener) withdrawForSkippedEdit(ctx context.Context, acct *account, ex Extracted) error {
	// An edit already ingested produced its own proposal; a redelivery must
	// not deny it.
	if _, err := l.Store.GetIncomingEvent(ctx, acct.userID, ex.Event.EventID); err == nil {
		return nil
	} else if !errors.Is(err, db.ErrIncomingEventNotFound) {
		return fmt.Errorf("check existing edit event: %w", err)
	}
	conv, err := l.Store.GetConversationByPeer(ctx, acct.userID, ex.Event.ChatTGID)
	if errors.Is(err, db.ErrConversationNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("lookup conversation for skipped edit: %w", err)
	}
	if _, err := l.Store.DenyPendingActionsForSourceMessage(ctx, acct.userID, conv.ID,
		ex.Event.MessageID, db.ReasonSourceEdited); err != nil {
		return fmt.Errorf("deny actions for edited message: %w", err)
	}
	return nil
}

func (l *Listener) setHistory(acct *account, api historyAPI) {
	l.mu.Lock()
	defer l.mu.Unlock()
	acct.history = api
}

func (l *Listener) historyFor(acct *account) historyAPI {
	l.mu.Lock()
	defer l.mu.Unlock()
	return acct.history
}

// checkHistory asks Telegram whether the chat holds a message older than the
// assistant install and records the answer on conv. A read that could not be
// made records nothing, which leaves the chat outside any audience that
// depends on its age; the peer's next message tries again. Only a failure to
// store an answer is returned.
func (l *Listener) checkHistory(ctx context.Context, acct *account, profile db.AgentProfile, conv *db.Conversation, accessHash int64) error {
	unknown := func(cause string, err error) {
		slog.Warn("agent listener: chat history unknown, message not answered",
			"user_id", acct.userID, "conversation_id", conv.ID, "cause", cause, "err", err)
	}
	if accessHash == 0 {
		accessHash = conv.PeerAccessHash
	}
	api := l.historyFor(acct)
	switch {
	case api == nil:
		unknown("no live client", nil)
		return nil
	case accessHash == 0:
		unknown("no access hash", nil)
		return nil
	}
	cutoff := profile.AssistantInstalledAt.Truncate(time.Second)
	readCtx, cancel := context.WithTimeout(ctx, historyCheckTimeout)
	defer cancel()
	res, err := api.MessagesGetHistory(readCtx, &tg.MessagesGetHistoryRequest{
		Peer:       &tg.InputPeerUser{UserID: conv.PeerTGID, AccessHash: accessHash},
		OffsetDate: int(cutoff.Unix()),
		Limit:      1,
	})
	if err != nil {
		unknown("read failed", err)
		return nil
	}
	prior, ok := priorMessageDate(res, cutoff)
	if !ok {
		unknown("unreadable response", nil)
		return nil
	}
	if err := l.Store.SetConversationHistory(ctx, acct.userID, conv.ID, cutoff, prior); err != nil {
		return err
	}
	if prior.IsZero() {
		conv.HistoryClearBefore = cutoff
	} else {
		conv.PriorMessageAt = prior
	}
	return nil
}

// priorMessageDate reads a history response asked for messages before
// cutoff. It returns the date of one, or zero when the response is a valid
// empty list; ok is false when the response proves neither.
func priorMessageDate(res tg.MessagesMessagesClass, cutoff time.Time) (time.Time, bool) {
	if res == nil {
		return time.Time{}, false
	}
	modified, ok := res.AsModified()
	if !ok {
		return time.Time{}, false
	}
	messages := modified.GetMessages()
	for _, raw := range messages {
		m, ok := raw.(interface{ GetDate() int })
		if !ok {
			continue
		}
		if at := telegramTime(m.GetDate()); !at.IsZero() && at.Before(cutoff) {
			return at, true
		}
	}
	return time.Time{}, len(messages) == 0
}
