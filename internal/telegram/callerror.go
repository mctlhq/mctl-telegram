package telegram

import (
	"errors"
	"fmt"
	"strings"

	"github.com/gotd/td/tgerr"
)

// ErrPeerNotAccessible marks a Telegram 400 peer refusal (PEER_ID_INVALID,
// CHANNEL_INVALID) that a helper re-phrased for the caller instead of
// returning the raw RPC error. Match it with errors.Is.
var ErrPeerNotAccessible = errors.New("telegram: peer not accessible")

// peerNotAccessibleError is the re-phrased refusal GetMessages returns when a
// peer cannot be resolved. Its text is the actionable guidance clients rely
// on ("call list_dialogs ..."), so it deliberately does NOT unwrap to the
// underlying *tgerr.Error: a caller that renders MTProto errors from a
// catalog would otherwise replace that guidance. It only answers errors.Is
// for ErrPeerNotAccessible, which is what IsCallerRefusal needs.
type peerNotAccessibleError struct {
	peer, code string
}

func (e *peerNotAccessibleError) Error() string {
	msg := fmt.Sprintf("peer %q could not be accessed (%s): it is not in your dialog list; "+
		"call list_dialogs and use an id exactly as returned there", e.peer, e.code)
	// A bare id has no access_hash; a public @username resolves without one.
	if !strings.HasPrefix(e.peer, "@") {
		msg += ", or pass the chat's @username if it has one"
	}
	return msg
}

func (e *peerNotAccessibleError) Is(target error) bool {
	return target == ErrPeerNotAccessible
}

// Refusals of a request that named something Telegram, or the server a
// file_url points at, does not have for this caller. The call sites keep their
// own wording (see callerFault); match with errors.Is.
var (
	// ErrPeerNotInDialogs: a bare peer id had no access hash and a dialog
	// list that was read successfully does not contain it. The list is the
	// recentDialogsLimit most recent dialogs, the same window get_messages
	// searches before refusing a peer, so an older chat lands here too.
	ErrPeerNotInDialogs = errors.New("telegram: peer not in the dialog list")
	// ErrMessageNotFound: the lookup succeeded and returned no such message.
	ErrMessageNotFound = errors.New("telegram: message not found")
	// ErrMessageNotInPeer: the message exists but belongs to another chat.
	ErrMessageNotInPeer = errors.New("telegram: message not in peer")
	// ErrFetchRejected: the file_url server answered with a 4xx status.
	ErrFetchRejected = errors.New("file_url rejected by its server")
)

// callerFault carries one of the sentinels above under a call site's own text.
type callerFault struct {
	kind error
	msg  string
}

func (e *callerFault) Error() string        { return e.msg }
func (e *callerFault) Is(target error) bool { return target == e.kind }

func newCallerFault(kind error, format string, args ...any) error {
	return &callerFault{kind: kind, msg: fmt.Sprintf(format, args...)}
}

// deploymentFaultCodes are MTProto 400s that say this deployment, not the
// caller, is broken: wrong or banned TG_API_ID/TG_API_HASH, or a layer the
// server failed to set up (for example after a gotd/td layer bump). Every
// call would fail with one of them, and since caller_error leaves both sides
// of the availability ratio, counting them as caller refusals would erase
// the outage from the SLI instead of burning it. The CONNECTION_* family is
// matched by prefix instead (see isDeploymentFault).
var deploymentFaultCodes = map[string]bool{
	"API_ID_INVALID":         true,
	"API_ID_PUBLISHED_FLOOD": true,
	"INPUT_METHOD_INVALID":   true,
	"INPUT_LAYER_INVALID":    true,
}

// isDeploymentFault reports whether an MTProto error message says this
// deployment is broken. Every CONNECTION_* error (CONNECTION_NOT_INITED,
// CONNECTION_LAYER_INVALID, CONNECTION_SYSTEM_EMPTY,
// CONNECTION_DEVICE_MODEL_EMPTY, CONNECTION_LANG_PACK_INVALID, ...) rejects
// the initConnection this server sent, which no caller argument can
// influence, so the whole family is matched by prefix rather than listed.
func isDeploymentFault(msg string) bool {
	return deploymentFaultCodes[msg] || strings.HasPrefix(msg, "CONNECTION_")
}

// IsCallerRefusal reports whether err is Telegram answering a request and
// refusing it as the caller's mistake: an MTProto 400 or 403 reply (an
// unknown peer, a missing permission), ErrPeerNotAccessible, one of the
// draft_reply refusals ErrNoExistingDialog, ErrCannotPost and ErrPeerDeleted,
// ErrBroadcastContent, ErrPeerNotInDialogs, ErrMessageNotFound,
// ErrMessageNotInPeer, ErrFetchRejected, or a topic refusal (ErrNotAForum, ErrTopicNotFound,
// ErrTopicClosed: the caller named a topic the chat does not have, or one
// that is closed).
// Such a reply proves the session and the service work, so availability SLIs
// must not count it as a failure.
//
// It is the single definition both SLIs use — borrowCallResult for the
// session-borrow SLI and the MCP layer for the tool-availability SLI — so the
// two cannot disagree on what a caller error is.
//
// False for everything else, on purpose: a session-auth rejection (even one
// Telegram sends as a 400, such as SESSION_PASSWORD_NEEDED), PEER_FLOOD and
// any other rate limit, a 400 that means this deployment is broken
// (isDeploymentFault), a Telegram 5xx, a transport failure, a cancelled or
// timed-out context, ErrPoolFull, and any error that is not an MTProto reply.
func IsCallerRefusal(err error) bool {
	if err == nil || sessionErrorFor(err) != nil {
		return false
	}
	// ErrNoExistingDialog, ErrCannotPost and ErrPeerDeleted are this
	// server's own policy refusals, read off a getPeerDialogs reply that
	// succeeded: the session worked, and the caller picked a conversation
	// draft_reply will not use.
	if errors.Is(err, ErrPeerNotAccessible) || errors.Is(err, ErrNoExistingDialog) || errors.Is(err, ErrCannotPost) || errors.Is(err, ErrPeerDeleted) || errors.Is(err, ErrBroadcastContent) || IsFrozenAccount(err) {
		return true
	}
	// The topic refusals are decided from a reply that succeeded (the forum
	// flag, the topic list), so like the refusals above they prove the
	// session works. Left out, list_topics on a chat that is not a forum
	// counted as an availability error: 14 of them, plus one other error,
	// are what tripped MctlTelegramToolAvailabilityFastBurn on 2026-11-07.
	if errors.Is(err, ErrNotAForum) || errors.Is(err, ErrTopicNotFound) || errors.Is(err, ErrTopicClosed) {
		return true
	}
	// A peer or message the caller named that is not there, and a file_url
	// its own server refused (33 of these from one client
	// tripped MctlTelegramToolAvailabilityFastBurn on 2026-12-04). A dialog
	// list or message lookup that itself failed carries none of these.
	if errors.Is(err, ErrPeerNotInDialogs) || errors.Is(err, ErrMessageNotFound) || errors.Is(err, ErrMessageNotInPeer) || errors.Is(err, ErrFetchRejected) {
		return true
	}
	var te *tgerr.Error
	if !errors.As(err, &te) || IsPeerFlood(err) || isDeploymentFault(te.Message) {
		return false
	}
	return te.Code == 400 || te.Code == 403
}
