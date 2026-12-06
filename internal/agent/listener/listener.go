package listener

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	gotdtelegram "github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/updates"
	"github.com/gotd/td/tg"

	"github.com/mctlhq/mctl-telegram/internal/agent/control"
	"github.com/mctlhq/mctl-telegram/internal/agent/policy"
	"github.com/mctlhq/mctl-telegram/internal/agent/queue"
	"github.com/mctlhq/mctl-telegram/internal/db"
	"github.com/mctlhq/mctl-telegram/internal/metrics"
	"github.com/mctlhq/mctl-telegram/internal/telegram"
)

const (
	sentMarkerTTL        = 2 * time.Minute
	durableSentMarkerTTL = 24 * time.Hour
	savedHistoryInterval = 5 * time.Second
	savedHistoryLimit    = 100
)

type account struct {
	userID          int64
	tgID            int64
	senderAllowlist map[int64]struct{}
	mgr             *updates.Manager
	savedCommandMu  sync.Mutex
	// history reads chat history over the account's live client, nil until
	// RunFor attaches one. Guarded by Listener.mu.
	history historyAPI
}

type sentMessageKey struct {
	userID    int64
	messageID int64
}

type CommandRouter interface {
	HandleSavedText(ctx context.Context, meta control.SavedMeta, text string) error
}

type Listener struct {
	Store   *db.Store
	Queue   *queue.Queue
	Router  CommandRouter
	Metrics *metrics.Registry

	mu       sync.Mutex
	accounts map[int64]*account
	// skipped remembers why the supervisor last left a listener-enabled
	// profile without a handler, so a persistent condition is reported once
	// when it appears and not on every 15 s tick.
	skipped map[int64]string
	// sentMessages correlates server-assigned Telegram message ids returned by
	// programmatic sends with their outgoing update echoes. Entries are consumed
	// once and expire defensively so a missed echo cannot suppress a future
	// human message if Telegram eventually reuses an id after a session reset.
	sentMessages sync.Map // sentMessageKey -> time.Time
}

func New(store *db.Store, q *queue.Queue, router CommandRouter, m *metrics.Registry) *Listener {
	return &Listener{Store: store, Queue: q, Router: router, Metrics: m, accounts: make(map[int64]*account), skipped: make(map[int64]string)}
}

// noteSkipped records why a listener-enabled profile has no handler and logs
// a Warn when the reason is new or changed. A profile that is switched on but
// never listens must be an explicit, visible state: the supervisor used to
// skip it without a word.
func (l *Listener) noteSkipped(userID int64, reason string) {
	l.mu.Lock()
	prev, seen := l.skipped[userID]
	l.skipped[userID] = reason
	l.mu.Unlock()
	if !seen || prev != reason {
		slog.Warn("agent supervisor: listener-enabled profile has no live listener", "user_id", userID, "reason", reason)
	}
}

// pruneSkipped forgets the reason of every profile that is no longer listener
// enabled, so a profile that is switched off and on again is reported again
// and the map cannot grow with deleted users.
func (l *Listener) pruneSkipped(enabled map[int64]struct{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for userID := range l.skipped {
		if _, ok := enabled[userID]; !ok {
			delete(l.skipped, userID)
		}
	}
}

// clearSkipped drops the remembered reason once the account is tracked again.
func (l *Listener) clearSkipped(userID int64) {
	l.mu.Lock()
	delete(l.skipped, userID)
	l.mu.Unlock()
}

// MarkSent implements telegram.AgentSentMarker. SendMessage calls it after
// Telegram assigns the message id and before returning to the tool handler.
func (l *Listener) MarkSent(userID, messageID int64) {
	if userID <= 0 || messageID <= 0 {
		return
	}
	if err := l.Store.MarkAgentSentMessage(context.Background(), userID, messageID, durableSentMarkerTTL); err != nil {
		slog.Error("persist agent sent marker failed", "user_id", userID, "message_id", messageID, "err", err)
	}
	l.sentMessages.Store(sentMessageKey{userID: userID, messageID: messageID}, time.Now())
}

func (l *Listener) consumeSent(ctx context.Context, userID, messageID int64) bool {
	key := sentMessageKey{userID: userID, messageID: messageID}
	v, ok := l.sentMessages.LoadAndDelete(key)
	durable, err := l.Store.ConsumeAgentSentMessage(ctx, userID, messageID, durableSentMarkerTTL)
	if err != nil {
		slog.Error("consume agent sent marker failed", "user_id", userID, "message_id", messageID, "err", err)
	} else if durable {
		return true
	}
	if !ok {
		return false
	}
	markedAt, ok := v.(time.Time)
	return ok && time.Since(markedAt) <= sentMarkerTTL
}

func (l *Listener) SetAccount(userID, tgID int64) bool {
	return l.SetAccountProfile(userID, tgID, "")
}

// SetAccountProfile installs or refreshes the listener-side fields of an
// enabled profile. The allowlist is deliberately held next to the live update
// manager so enforcement happens before any conversation, event, or job is
// persisted. An empty list preserves the historical allow-all behavior.
func (l *Listener) SetAccountProfile(userID, tgID int64, senderAllowlist string) bool {
	if tgID == 0 {
		return false
	}
	allowed := parseSenderAllowlist(senderAllowlist)
	l.mu.Lock()
	defer l.mu.Unlock()
	if a, ok := l.accounts[userID]; ok && a.tgID == tgID {
		a.senderAllowlist = allowed
		return true
	}
	acct := &account{userID: userID, tgID: tgID, senderAllowlist: allowed}
	acct.mgr = updates.New(updates.Config{
		Handler:      l.dispatcherFor(acct),
		Storage:      &telegram.UpdateStateStore{UserID: userID, Store: l.Store},
		AccessHasher: &telegram.UpdateStateStore{UserID: userID, Store: l.Store},
	})
	l.accounts[userID] = acct
	return true
}

func parseSenderAllowlist(csv string) map[int64]struct{} {
	if strings.TrimSpace(csv) == "" {
		return nil
	}
	allowed := make(map[int64]struct{})
	for _, raw := range strings.Split(csv, ",") {
		id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err == nil && id > 0 {
			allowed[id] = struct{}{}
		}
	}
	return allowed
}

func (l *Listener) senderAllowed(acct *account, senderTGID int64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if acct.senderAllowlist == nil {
		return true
	}
	_, ok := acct.senderAllowlist[senderTGID]
	return ok
}

func (l *Listener) RemoveAccount(userID int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.accounts, userID)
}

func (l *Listener) ActiveUserIDs() []int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	ids := make([]int64, 0, len(l.accounts))
	for id := range l.accounts {
		ids = append(ids, id)
	}
	return ids
}

func (l *Listener) get(userID int64) (*account, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	a, ok := l.accounts[userID]
	return a, ok
}

func (l *Listener) HandlerFor(userID int64) gotdtelegram.UpdateHandler {
	a, ok := l.get(userID)
	if !ok {
		return nil
	}
	return a.mgr
}

func (l *Listener) RunFor(ctx context.Context, userID int64, c *gotdtelegram.Client) error {
	a, ok := l.get(userID)
	if !ok {
		<-ctx.Done()
		return ctx.Err()
	}
	return l.runWithPoller(ctx, a, c.API(), func(ctx context.Context) error {
		// updates.Manager retains its internal state after Run exits and
		// rejects a second Run as "already authorized". Pool reconnects invoke
		// RunFor again on the same account, so clear only the in-memory
		// runtime state first; the DB watermark remains intact and is reloaded
		// by Run for gap recovery.
		a.mgr.Reset()
		return a.mgr.Run(ctx, c.API(), a.tgID, updates.AuthOptions{})
	})
}

// runWithPoller runs the update loop alongside the Saved Messages poller.
// When the poller reports that Telegram rejected the auth key, the update
// loop is cancelled and that error is returned, so the pool's client exits
// and finishRun revokes the session row. Without this a dead key was polled
// every savedHistoryInterval until something else noticed (about 49k
// rejected calls over three days on preview, 2026-10-24..26).
func (l *Listener) runWithPoller(ctx context.Context, a *account, api historyAPI, run func(context.Context) error) error {
	l.setHistory(a, api)
	defer l.setHistory(a, nil)
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	pollCtx, cancelPoll := context.WithCancel(ctx)
	pollDone := make(chan error, 1)
	go func() {
		err := l.runSavedHistoryPoller(pollCtx, a, api)
		if err != nil {
			cancelRun()
		}
		pollDone <- err
	}()

	runErr := run(runCtx)
	cancelPoll()
	if pollErr := <-pollDone; pollErr != nil {
		return pollErr
	}
	return runErr
}

func (l *Listener) dispatcherFor(acct *account) tg.UpdateDispatcher {
	d := tg.NewUpdateDispatcher()
	d.OnNewMessage(func(ctx context.Context, e tg.Entities, u *tg.UpdateNewMessage) error {
		return l.onMessage(ctx, acct, e, u.Message, false)
	})
	d.OnEditMessage(func(ctx context.Context, e tg.Entities, u *tg.UpdateEditMessage) error {
		return l.onMessage(ctx, acct, e, u.Message, true)
	})
	d.OnDeleteMessages(func(ctx context.Context, _ tg.Entities, u *tg.UpdateDeleteMessages) error {
		return l.onDelete(ctx, acct, u.Messages)
	})
	return d
}

// onDelete records deletions of incoming private messages (#949) so a draft
// built from a deleted message is never sent. UpdateDeleteMessages covers the
// account's private chats and basic groups; ids that match no ingested DM are
// a no-op in the store. Errors are returned to updates.Manager for the same
// reason as in onMessage: acknowledging a delete we failed to record would
// lose it for good.
func (l *Listener) onDelete(ctx context.Context, acct *account, ids []int) error {
	// The sweep is cleanup only: a failure must not hold back recording the
	// deletes below, which is what withdraws drafts.
	if err := l.Store.SweepExpiredPendingDeletes(ctx); err != nil {
		slog.Warn("agent listener: sweep of expired pending deletes failed", "user_id", acct.userID, "err", err)
	}
	kept := 0
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		res, err := l.Store.RecordMessageDelete(ctx, acct.userID, acct.tgID, int64(id))
		if err != nil {
			return fmt.Errorf("record message delete: %w", err)
		}
		if res.Recorded > 0 {
			slog.Info("agent listener: source message deleted",
				"user_id", acct.userID, "denied_actions", res.DeniedActions, "ignored_jobs", res.IgnoredJobs)
		}
		kept += res.Pending
	}
	// Most kept deletes are the owner's own messages, which are never
	// ingested; clearing a chat history yields many, so one Debug line.
	if kept > 0 {
		slog.Debug("agent listener: deletes kept for messages not yet ingested", "user_id", acct.userID, "count", kept)
	}
	return nil
}

// onMessage returns persistence failures to updates.Manager. A nil return tells
// gotd it may advance PTS/seq, so swallowing a DB error here would permanently
// acknowledge and lose the update. Returning the error stops the manager; the
// supervisor reconnects and getDifference retries from the stored watermark.
func (l *Listener) onMessage(ctx context.Context, acct *account, ents tg.Entities, m tg.MessageClass, isEdit bool) error {
	msg, ok := m.(*tg.Message)
	if !ok {
		return nil
	}
	// Debug only, and never the text: this line says an update reached the
	// handler at all, which is the first question when a message seems lost.
	slog.Debug("agent listener: update received", "user_id", acct.userID, "message_id", msg.ID, "out", msg.Out, "edit", isEdit)
	// Programmatic sends made through telegram.SendMessage are echoed back as
	// ordinary Out messages on the same user session. Consume their marker before
	// extraction so only a genuinely human outgoing message triggers takeover.
	// Only a new message can be such an echo: SendMessage never edits, so an
	// edit of an agent-sent message is the owner's own hand (#993). The marker
	// is not consumed on that path either, because a send made through the
	// listener's own session gets no echo and its marker would otherwise
	// swallow the owner's first edit within the marker TTL.
	//
	// A new message can still carry an edit: with no echo of the send, the
	// owner's edit from another session can reach this session through gap
	// recovery as the agent's message itself, delivered once as new with
	// edit_date and the edited text and no separate edit update (seen live on
	// preview, #993). An agent-sent message with an edit date was therefore
	// edited after the send, and the agent never edits, so it is handled as
	// the owner's edit. A hidden edit (edit_hide) is still Telegram's own.
	if msg.Out && !isEdit && l.consumeSent(ctx, acct.userID, int64(msg.ID)) {
		if msg.EditDate == 0 || msg.EditHide {
			return nil
		}
		isEdit = true
	}
	// No marker does not yet make it the owner's message. An agent send
	// whose RPC answer was lost (a timeout, a crash, a recovery retry
	// answered RANDOM_ID_DUPLICATE) never learned its message id, so it
	// never set a marker, yet Telegram may have delivered it and now echoes
	// it here (#1029). Reading that echo as a takeover would pause the chat
	// and deny the very action that sent it. The edit rules above apply: an
	// edited copy is the owner's hand.
	if msg.Out && !isEdit && (msg.EditDate == 0 || msg.EditHide) {
		if peer, ok := msg.PeerID.(*tg.PeerUser); ok {
			matched, err := l.Store.MatchUnconfirmedAgentSend(ctx, acct.userID, peer.UserID, int64(msg.ID),
				msg.Message, time.Now().Add(-durableSentMarkerTTL))
			if err != nil {
				// Could not tell whose message it is. Returning the error
				// retries the update instead of guessing either way.
				return fmt.Errorf("match unconfirmed agent send: %w", err)
			}
			if matched {
				return nil
			}
		}
	}
	ex, ok := ExtractMessage(acct.userID, acct.tgID, msg, ents, isEdit)
	if !ok {
		slog.Debug("agent listener: message not agent-relevant", "user_id", acct.userID, "message_id", msg.ID)
		return nil
	}
	if (ex.Event.Kind == db.EventKindPrivateMessage || ex.Event.Kind == db.EventKindMessageEdit) &&
		!l.senderAllowed(acct, ex.Event.SenderTGID) {
		slog.Debug("agent listener: sender not in the allowlist", "user_id", acct.userID, "sender_tg_id", ex.Event.SenderTGID, "message_id", msg.ID)
		return nil
	}
	// A chat the owner hid on the manage page (#1152) is out of every
	// client's reach, the assistant's included. Saved Messages commands are
	// the owner's own channel to the runtime and stay readable.
	if ex.Event.Kind != db.EventKindSavedCommand {
		hidden, err := l.Store.IsDialogHidden(ctx, acct.userID, fmt.Sprintf("user:%d", ex.Event.ChatTGID))
		if err != nil {
			// Could not tell; retry the update rather than read a chat
			// that may be hidden.
			return fmt.Errorf("hidden chat check: %w", err)
		}
		if hidden {
			slog.Debug("agent listener: chat is hidden on the manage page", "user_id", acct.userID, "message_id", msg.ID)
			return nil
		}
	}
	if err := l.persistExtracted(ctx, acct, ex); err != nil {
		slog.Warn("agent listener persist failed", "user_id", acct.userID, "kind", ex.Event.Kind, "err", err)
		return err
	}
	return nil
}

// logIngest says what became of an ingested message. A job whose conversation
// is not active (the owner replied in the thread, or paused it) is created and
// at once marked ignored by Queue.Ingest, so the sender gets no answer and
// nothing else records why; that case is logged at Info. The state is the one
// read just before the ingest, which is what the ingest transaction sees unless
// the owner changed it in between. No message text is logged.
func (l *Listener) logIngest(userID int64, conv *db.Conversation, jobID int64, enqueued bool) {
	switch {
	case !enqueued:
		slog.Debug("agent listener: event already ingested, nothing queued", "user_id", userID, "conversation_id", conv.ID)
	case conv.State != db.ConversationActive:
		slog.Info("agent listener: job ignored, conversation is not active", "user_id", userID, "conversation_id", conv.ID, "state", conv.State, "job_id", jobID)
	default:
		slog.Debug("agent listener: job queued", "user_id", userID, "conversation_id", conv.ID, "job_id", jobID)
	}
}

func (l *Listener) persistExtracted(ctx context.Context, acct *account, ex Extracted) error {
	if ex.Event.Kind != db.EventKindSavedCommand {
		return l.persist(ctx, acct, ex)
	}
	acct.savedCommandMu.Lock()
	defer acct.savedCommandMu.Unlock()
	return l.persist(ctx, acct, ex)
}

func (l *Listener) persist(ctx context.Context, acct *account, ex Extracted) error {
	if skip, err := l.skipReplayed(ctx, acct, ex); err != nil || skip {
		return err
	}
	switch ex.Event.Kind {
	case db.EventKindPrivateMessage, db.EventKindMessageEdit:
		username, displayName := senderIdentityFromMeta(ex.Event.Meta)
		conv, err := l.Store.EnsureConversation(ctx, acct.userID, ex.Event.ChatTGID, username, displayName)
		if err != nil {
			return fmt.Errorf("ensure conversation: %w", err)
		}
		// A no-op when ex.SenderAccessHash is 0 (see the method's doc
		// comment) — every inbound message from a peer we can still resolve
		// carries a usable hash, so this reaches a working value within one
		// exchange even for a conversation that predates this fix.
		if err := l.Store.SetConversationPeerAccessHash(ctx, acct.userID, ex.Event.ChatTGID, ex.SenderAccessHash); err != nil {
			return fmt.Errorf("set conversation peer access hash: %w", err)
		}
		if err := l.Store.SetConversationPeerContact(ctx, acct.userID, ex.Event.ChatTGID, ex.SenderContact); err != nil {
			return fmt.Errorf("set conversation peer contact: %w", err)
		}
		if ex.SenderContact != "" {
			conv.PeerContact = ex.SenderContact
		}
		// A chat outside the assistant's audience never becomes a job: no
		// body is stored and no model run is spent on it. Policy checks the
		// same rule again before every proposal and send.
		profile, err := l.Store.GetAgentProfile(ctx, acct.userID)
		if err != nil && !errors.Is(err, db.ErrAgentProfileNotFound) {
			return fmt.Errorf("load profile for audience: %w", err)
		}
		if err == nil {
			if policy.NeedsHistoryCheck(*profile, *conv) {
				if err := l.checkHistory(ctx, acct, *profile, conv, ex.SenderAccessHash); err != nil {
					return err
				}
			}
			if reason, out := policy.AudienceExcluded(*profile, *conv); out {
				slog.Debug("agent listener: outside the assistant's audience", "user_id", acct.userID, "conversation_id", conv.ID, "reason", reason)
				return nil
			}
		}
		if ex.Event.Kind == db.EventKindMessageEdit {
			// gotd delivers updates at least once — the SAME edit can arrive
			// again later (a reconnect/gap-recovery replay), and Queue.Ingest
			// already treats that redelivery as a no-op via its unique
			// event_id constraint. But this deny call has no such dedup of
			// its own: a Codex finding on #307 caught that a redelivered
			// edit re-runs DenyPendingActionsForConversation, which would
			// deny the FRESH, correctly-edited proposal the FIRST delivery's
			// job already produced — while the redelivered Ingest is a
			// no-op and creates nothing to replace it, leaving the
			// conversation with no valid pending action at all. Checking
			// whether this exact event_id was already ingested — the same
			// idempotency check EventKindOwnerOutgoing below already uses —
			// makes the whole block (deny + ingest) a no-op together on a
			// redelivery, not just the ingest half.
			if _, err := l.Store.GetIncomingEvent(ctx, acct.userID, ex.Event.EventID); err == nil {
				return nil
			} else if !errors.Is(err, db.ErrIncomingEventNotFound) {
				return fmt.Errorf("check existing edit event: %w", err)
			}
			// Must run BEFORE Queue.Ingest below, not after: Ingest publishes
			// the new job as immediately claimable, and Ingest/this deny are
			// two separate transactions, not one atomic unit. Denying AFTER
			// publishing left a window where a poller could claim that job,
			// propose a fresh (correctly-edited) reply, and have this same
			// deny call catch that brand-new action too — ordering, not a
			// synchronization primitive, is what closes the window. A draft
			// the agent already proposed from the pre-edit text must not go
			// out unchanged — deny it and let the new job (enqueued below,
			// carrying the edited event under its own :e<ts> event id)
			// produce a fresh proposal from the current text. Actions
			// already `executing` are left alone by design (see
			// DenyPendingActionsForConversation) — deliberately not treated
			// as an error here: a message edit racing an in-flight send is
			// expected, not exceptional.
			if _, err := l.Store.DenyPendingActionsForSourceMessage(ctx, acct.userID, conv.ID,
				ex.Event.MessageID, db.ReasonSourceEdited); err != nil {
				return fmt.Errorf("deny actions for edited message: %w", err)
			}
		}
		// Queue.Ingest atomically commits the event, job, and conversation's
		// last_incoming_at timestamp. Duplicate gotd redeliveries are a no-op and
		// therefore cannot make an old conversation look newly active.
		jobID, enqueued, err := l.Queue.Ingest(ctx, ex.Event, conv.ID)
		if err != nil {
			return fmt.Errorf("ingest event and job: %w", err)
		}
		l.logIngest(acct.userID, conv, jobID, enqueued)
		return nil

	case db.EventKindOwnerOutgoing:
		// Apply takeover before writing the audit event. Both operations are
		// idempotent; a crash between them causes redelivery and another state
		// write rather than leaving a committed event that suppresses takeover.
		if _, err := l.Store.GetIncomingEvent(ctx, acct.userID, ex.Event.EventID); err == nil {
			return nil
		} else if !errors.Is(err, db.ErrIncomingEventNotFound) {
			return fmt.Errorf("check owner event: %w", err)
		}
		conv, err := l.Store.GetConversationByPeer(ctx, acct.userID, ex.Event.ChatTGID)
		if err != nil && !errors.Is(err, db.ErrConversationNotFound) {
			return fmt.Errorf("lookup conversation for takeover: %w", err)
		}
		if err == nil {
			if err := l.Store.SetConversationState(ctx, acct.userID, conv.ID, db.ConversationTakenOver); err != nil {
				return fmt.Errorf("set taken over: %w", err)
			}
			// The owner typing to this peer is an engagement event (#953):
			// it releases after_owner_engaged profile fields for the next
			// OwnerEngagementWindow, counted from when the message was
			// sent, not from when it reached us, so a backlog replay of an
			// old message cannot open a fresh window. Idempotent, so a
			// redelivery after a failure here only re-stamps.
			if at, ok := ownerEngagementTime(ex.SentAt, time.Now()); ok {
				if err := l.Store.MarkConversationOwnerEngaged(ctx, acct.userID, ex.Event.ChatTGID, at); err != nil {
					return fmt.Errorf("mark owner engaged: %w", err)
				}
			}
			// control.Router.handleTakeover (the explicit /mctl takeover
			// command) has always denied pending actions in the same breath
			// as the state transition — this automatically-detected
			// takeover path (the owner just replying directly, without
			// typing a command) did not, which a Codex finding on #307
			// caught as a real race: executor.send reads the conversation
			// and evaluates policy, then performs a separate approved→
			// executing CAS a few lines later; if this DenyPendingActionsFor-
			// Conversation call had never run at all, that CAS could land in
			// the gap and still succeed, sending the agent's reply on top of
			// the owner's own message. Calling it here closes that gap the
			// same way handleTakeover's does: the CAS and this UPDATE
			// contend on the SAME row's status column, so whichever commits
			// first wins and the other's WHERE clause simply stops matching
			// — ordinary optimistic concurrency, no new locking primitive
			// needed. Best-effort like handleTakeover's isn't (that one
			// propagates the error) — but here a failure must not block
			// insertAuditEvent below from ever running, or this idempotent
			// dedup check would keep re-attempting the same takeover
			// detection forever.
			if _, err := l.Store.DenyPendingActionsForConversation(ctx, acct.userID, conv.ID, "owner sent a message directly"); err != nil {
				slog.Warn("agent listener: deny pending actions on auto-detected takeover failed", "user_id", acct.userID, "conversation_id", conv.ID, "err", err)
			}
		}
		return l.insertAuditEvent(ctx, ex.Event)

	case db.EventKindSavedCommand:
		// Commands are delivered at-least-once. We first check the audit dedup
		// row, then execute the idempotent router, then persist the audit row.
		// A crash after routing but before the insert may repeat a command, but a
		// crash can no longer silently lose it. Control handlers must therefore
		// remain idempotent (approve/pause/continue/status already are).
		if _, err := l.Store.GetIncomingEvent(ctx, acct.userID, ex.Event.EventID); err == nil {
			return nil
		} else if !errors.Is(err, db.ErrIncomingEventNotFound) {
			return fmt.Errorf("check saved command event: %w", err)
		}
		if l.Router != nil && ex.SavedCommandText != "" {
			meta := control.SavedMeta{
				UserID:      acct.userID,
				SelfTGID:    acct.tgID,
				ChatTGID:    ex.Event.ChatTGID,
				TGMessageID: ex.Event.MessageID,
			}
			if err := l.Router.HandleSavedText(ctx, meta, ex.SavedCommandText); err != nil {
				return fmt.Errorf("route saved command: %w", err)
			}
		}
		return l.insertAuditEvent(ctx, ex.Event)
	}
	return nil
}

func (l *Listener) insertAuditEvent(ctx context.Context, ev db.IncomingEvent) error {
	_, inserted, err := l.Store.InsertIncomingEvent(ctx, ev)
	if err != nil {
		return fmt.Errorf("insert audit event: %w", err)
	}
	if inserted && l.Metrics != nil {
		l.Metrics.AgentEventsReceivedTotal.WithLabelValues(ev.Kind).Inc()
	}
	return nil
}

// ownerEngagementTime is the engagement stamp for an owner message sent at
// sentAt. An unknown send time engages nothing: the window must never be
// opened on a guess. A send time in the future (clock skew) is clamped to
// now so it cannot stretch the window.
func ownerEngagementTime(sentAt, now time.Time) (time.Time, bool) {
	if sentAt.IsZero() {
		return time.Time{}, false
	}
	if sentAt.After(now) {
		return now, true
	}
	return sentAt, true
}
