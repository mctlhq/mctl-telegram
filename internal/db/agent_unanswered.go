package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/sanitize"
)

// NotificationUnanswered tells the owner that a job ended and its chat got
// no reply (#1646).
const NotificationUnanswered = "unanswered"

// Policy reasons for denials the owner caused or already knows about. They
// live here so the unanswered-chat rule and the policy engine cannot drift.
const (
	ReasonGlobalKill      = "global kill switch engaged"
	ReasonSenderBlocked   = "sender is blocked"
	ReasonAutopilotPaused = "autopilot paused for this account"
	ReasonInstallChanged  = "the assistant install changed since this work began"
	// AudienceReasonPrefix starts every audience exclusion reason.
	AudienceReasonPrefix = "audience: "
	// AudienceExcludedSuffix ends an audience reason that is the owner's
	// own exclusion. Any other audience reason means the class could not be
	// told, and is not the owner's choice.
	AudienceExcludedSuffix = " are excluded"
)

// unansweredAlertWindow bounds the alert to one per conversation, so an
// outage that fails every message of a chat does not fill Saved Messages or
// the shared delivery batch.
const unansweredAlertWindow = 6 * time.Hour

const maxPeerLabelRunes = 64

// silentDenial reports a denial that must not raise the alert: the owner
// chose it (or has a separate alert for it), or newer work replaces it.
func silentDenial(reasons string) bool {
	for _, r := range strings.Split(reasons, "; ") {
		switch r {
		case ReasonGlobalKill, ReasonSenderBlocked, ReasonAutopilotPaused, ReasonInstallChanged,
			ReasonSourceEdited, ReasonSourceDeleted:
			return true
		}
		// Only an exclusion is the owner's choice. Any other audience reason
		// (a class that could not be told, no install time) leaves the chat
		// unanswered for missing data, which the owner should hear about.
		if strings.HasPrefix(r, AudienceReasonPrefix) && strings.HasSuffix(r, AudienceExcludedSuffix) {
			return true
		}
	}
	return false
}

// queueUnansweredAlertTx queues one owner notification, in the transaction
// that ends the job, when the job leaves its chat without a reply: its draft
// was denied, or it failed for good. It stays quiet when a reply exists in
// any other state (sent, approved, waiting for the owner, rejected by them),
// when the owner holds the chat or paused the agent, and for a job that
// ended without proposing anything, which is the assistant choosing not to
// answer. The body names the chat and the refusal, never message text.
func (s *Store) queueUnansweredAlertTx(ctx context.Context, tx *sql.Tx, jobID int64, status string, now time.Time) error {
	if s.Crypt == nil {
		return nil
	}
	var (
		userID, convID    int64
		convState, mode   string
		paused            bool
		username, display sql.NullString
	)
	err := tx.QueryRowContext(ctx,
		`SELECT j.user_id, c.id, c.state, c.peer_username, c.peer_display_name, p.mode, p.autopilot_paused
		   FROM agent_jobs j
		   JOIN conversations c ON c.id = j.conversation_id AND c.user_id = j.user_id
		   JOIN agent_profiles p ON p.user_id = j.user_id
		  WHERE j.id = $1`, jobID,
	).Scan(&userID, &convID, &convState, &username, &display, &mode, &paused)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load job for unanswered alert: %w", err)
	}
	if convState != ConversationActive || paused || mode == AgentModeOff {
		return nil
	}

	rows, err := tx.QueryContext(ctx,
		`SELECT status, policy_reasons FROM agent_actions WHERE job_id = $1 AND action_type = $2`,
		jobID, ActionTypeReply)
	if err != nil {
		return fmt.Errorf("load replies for unanswered alert: %w", err)
	}
	var denial string
	denied, handled := false, false
	for rows.Next() {
		var actionStatus string
		var reasons sql.NullString
		if err := rows.Scan(&actionStatus, &reasons); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan reply for unanswered alert: %w", err)
		}
		if actionStatus != ActionDenied || silentDenial(reasons.String) {
			handled = true
			continue
		}
		denied, denial = true, reasons.String
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close replies for unanswered alert: %w", err)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read replies for unanswered alert: %w", err)
	}
	failed := status == JobFailed || status == JobDeadLetter
	if handled || (!denied && !failed) {
		return nil
	}

	res, err := tx.ExecContext(ctx,
		`UPDATE conversations SET unanswered_alert_at = $1
		  WHERE id = $2 AND user_id = $3 AND (unanswered_alert_at IS NULL OR unanswered_alert_at < $4)`,
		now, convID, userID, now.Add(-unansweredAlertWindow))
	if err != nil {
		return fmt.Errorf("throttle unanswered alert: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("throttle unanswered alert: %w", err)
	} else if n == 0 {
		return nil
	}

	cause := "the assistant failed to process the message"
	if denied {
		cause = "its draft was refused (" + denial + ")"
	}
	msg := fmt.Sprintf("No reply was sent to %s (conversation %d): %s. Details: /mctl show %d. This alert repeats for this chat at most once in %d hours.",
		peerLabel(display.String, username.String), convID, cause, convID, int(unansweredAlertWindow/time.Hour))
	body, err := s.Crypt.SealForUser([]byte(msg), userID)
	if err != nil {
		return fmt.Errorf("seal unanswered alert: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO owner_notifications(user_id, kind, action_id, body_encrypted, status)
		 VALUES($1,$2,NULL,$3,$4)`,
		userID, NotificationUnanswered, body, NotificationPending); err != nil {
		return fmt.Errorf("queue unanswered alert: %w", err)
	}
	return nil
}

// peerLabel names a chat in an owner message. Both inputs are the peer's own
// text, so they are folded to one short line.
func peerLabel(display, username string) string {
	// sanitize.Name also drops control and format characters, so a bidi
	// override in a display name cannot reorder the rest of the message.
	if name := oneLine(sanitize.Name(display, maxPeerLabelRunes)); name != "" && name != "[empty]" {
		return name
	}
	if name := oneLine(sanitize.Name(username, maxPeerLabelRunes)); name != "" && name != "[empty]" {
		return "@" + name
	}
	return "a sender"
}

// oneLine folds every run of Unicode white space to one space. sanitize.Name
// keeps the line and paragraph separators (U+2028, U+2029), which a Telegram
// client draws as a line break. U+0085 is a control character and is already
// removed there.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
