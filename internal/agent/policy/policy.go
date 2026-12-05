// Package policy is the server-side authority on what the communication agent
// may do. Model output and system prompts are never treated as a security
// boundary: every proposed action is evaluated here before it can reach
// Telegram.
package policy

import (
	"errors"
	"fmt"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mctlhq/mctl-telegram/internal/agent/schedule"
	"github.com/mctlhq/mctl-telegram/internal/db"
)

// telegramMaxMessageLen is Telegram's hard per-message character cap — see
// internal/sanitize.UserContent's doc comment ("pass 4096 for Telegram
// message bodies") for the same constant used elsewhere in this codebase.
const telegramMaxMessageLen = 4096

// Decision is the outcome of evaluating a proposed action.
type Decision string

const (
	Allow           Decision = "allow"
	RequireApproval Decision = "require_approval"
	Deny            Decision = "deny"
)

// DisclosureSep is the separator used by the executor when it appends the AI
// disclosure to an outgoing reply. The reply-length policy counts it.
const DisclosureSep = "\n"

// EffectiveDisclosure is the disclosure line the executor appends to a reply
// for this profile: the configured text, or "" when the account owner has
// explicitly opted out with DisclosureDisabled. Evaluate's length budget and
// the executor's append both go through it so they can never disagree.
func EffectiveDisclosure(p db.AgentProfile) string {
	if p.DisclosureDisabled {
		return ""
	}
	return p.DisclosureText
}

// Action is a proposed agent action associated with a DB conversation.
type Action struct {
	Type     string
	Intent   string
	Text     string
	PeerTGID int64
}

// Input contains all state required by Evaluate. Evaluate performs no I/O.
type Input struct {
	Profile          db.AgentProfile
	Conversation     db.Conversation
	Action           Action
	RecentAgentSends []time.Time
	GlobalKill       bool
	Now              time.Time
	// ProtectedField is the owner_profile disclosure match for Action.Text
	// (#953), computed by the caller because the profile document is
	// encrypted per tenant and this package stays free of storage. Nil means
	// the text echoes no field the agent may not disclose right now.
	ProtectedField *ProtectedField
	// SourceSuperseded is db.SourceEdited or db.SourceDeleted when a message
	// the action's job was built from has since been edited or deleted by its
	// sender (#949, #950), computed by the caller from the event log. "" means
	// the source is current or the action is not tied to a job.
	SourceSuperseded string
	// InstallRevision is the install revision the action's work was created
	// under (its job's, or the stored action's). It must be nonzero: Evaluate
	// denies 0 (DenyInstallRevisionMissing). A caller with no job, such as a
	// standalone proposal, passes the SERVER-VERIFIED current profile
	// revision, never a value taken from the request (#1018, #1266).
	InstallRevision int64
	// ForkPromoted reports that the private fork the profile runs is
	// promoted for guarded mode (P4.3, #1044). Until the promotion step
	// exists, no production caller sets it, so guarded on a fork stays
	// observe; internal/agenteval's guarded dry run sets it to measure what
	// a fork would auto-send once promoted. It means nothing for a catalog
	// assistant.
	ForkPromoted bool
}

// ProtectedField names an owner_profile field whose value a reply echoes
// although the agent may not disclose it: a never field, or an
// after_owner_engaged one before the owner engaged with the peer. Key is the
// field path; the value itself never enters policy reasons or audit rows.
type ProtectedField struct {
	Key   string
	Never bool
}

// DenyCode is a stable, closed-set machine identifier for a denial, safe to
// use as a Prometheus label value. Result.Reasons stays free text for humans
// and the audit trail; three of those strings interpolate a runtime value
// (strconv.Quote of a mode/state/action type) and are therefore unbounded.
type DenyCode string

const (
	DenyGlobalKill        DenyCode = "global_kill"
	DenyUserMismatch      DenyCode = "user_mismatch"
	DenyModeOff           DenyCode = "mode_off"
	DenyModeUnrecognized  DenyCode = "mode_unrecognized"
	DenyAutopilotPaused   DenyCode = "autopilot_paused"
	DenyConvTakenOver     DenyCode = "conversation_taken_over"
	DenyConvClosed        DenyCode = "conversation_closed"
	DenyConvPaused        DenyCode = "conversation_paused"
	DenyConvStateUnknown  DenyCode = "conversation_state_unrecognized"
	DenySenderBlocked     DenyCode = "sender_blocked"
	DenyActionTypeUnknown DenyCode = "action_type_unrecognized"
	DenyPeerMismatch      DenyCode = "peer_mismatch"
	DenyNoDisclosure      DenyCode = "no_disclosure_text"
	DenyEmptyReply        DenyCode = "empty_reply"
	DenyReplyTooLong      DenyCode = "reply_too_long"
	DenyReplyURL          DenyCode = "reply_contains_url"
	DenyReplyCredentials  DenyCode = "reply_contains_credentials"
	DenyReplyNeverField   DenyCode = "reply_contains_never_field"
	DenyIntentNever       DenyCode = "intent_never"
	DenyAudienceExcluded  DenyCode = "audience_excluded"
	DenyInstallChanged    DenyCode = "install_changed"
	DenySourceSuperseded  DenyCode = "source_message_superseded"
	// DenyInstallRevisionMissing: Evaluate got InstallRevision 0. Distinct
	// from DenyInstallChanged, which is a nonzero stale revision (#1266).
	DenyInstallRevisionMissing DenyCode = "install_revision_missing"
	// DenyLegacyInstallRevisionMissing: a persisted pending action carries
	// install revision 0. It is denied, never rewritten or upgraded. Returned
	// by the executor's approve/send/recover paths, not by Evaluate.
	DenyLegacyInstallRevisionMissing DenyCode = "legacy_install_revision_missing"
	// DenyJobBindingMissing and DenyJobBindingMismatch are returned by the
	// agent API's binding gate, not by Evaluate: a job credential omitted its
	// job (or attempt), or named a job/conversation that does not match the
	// credential or does not exist for the account (#1267).
	DenyJobBindingMissing  DenyCode = "job_binding_missing"
	DenyJobBindingMismatch DenyCode = "job_binding_mismatch"
	// DenyToolNotAllowed is not returned by Evaluate: the agent API's tool
	// gate counts it when a request reaches a tool outside the caller's
	// tool set (internal/agent/tools.Endpoints).
	DenyToolNotAllowed DenyCode = "tool_not_allowed"
	DenyUnknown        DenyCode = "unknown" // fallback only
)

// ReasonAutopilotPaused is the exact reason string a pause denial carries.
// Exported because internal/agentapi matches it against the PERSISTED
// AgentAction.PolicyReasons to decide whether to queue the owner pause
// alert; an inline literal there would silently stop matching if this
// wording ever changed. PolicyReasons is the "; "-joined reason list, and
// the caller compares whole elements of it rather than the joined string,
// so appending a second reason to this denial does not break the match.
const ReasonAutopilotPaused = db.ReasonAutopilotPaused

// ReasonInstallChanged is the reason an install-revision denial carries.
// Exported so the executor and /mctl approve can recognise it.
const ReasonInstallChanged = db.ReasonInstallChanged

// ReasonInstallRevisionMissing is the reason an Evaluate input without an
// install revision carries.
const ReasonInstallRevisionMissing = "no install revision to judge this work against"

// ReasonLegacyInstallRevisionMissing is the reason stored on a pending action
// whose persisted install revision is 0. Exported so the executor and
// /mctl approve can recognise it.
const ReasonLegacyInstallRevisionMissing = "this draft has no recorded assistant install revision"

// Result contains the policy decision and user-facing/audit reasons.
type Result struct {
	Decision Decision
	Reasons  []string
	// Code is set only when Decision == Deny. Use DenyCode() rather than
	// reading this field directly so a deny site that forgets to set it
	// degrades to the bounded DenyUnknown fallback instead of an empty label.
	Code DenyCode
}

// DenyCode returns r.Code, or DenyUnknown if it is empty — e.g. a future
// deny(...) call site that omits a code. Safe to call regardless of
// Decision; callers should still guard on Decision == Deny before treating
// the result as a denial.
func (r Result) DenyCode() DenyCode {
	if r.Code == "" {
		return DenyUnknown
	}
	return r.Code
}

func deny(code DenyCode, reasons ...string) Result {
	return Result{Decision: Deny, Reasons: reasons, Code: code}
}

const (
	reasonReplyTooLong = "reply exceeds max length once the disclosure is appended"
	reasonReplyURL     = "reply contains a URL"
)

// RedraftableReasons returns the stored reasons of the denials that concern
// only the shape of a draft, so the same job may propose a corrected one
// (#1646). Every other denial is final for its job: it follows from the
// account, the conversation or the sender, or (a never intent, a never field,
// credential-like text) a second try would only be a way around the rule.
func RedraftableReasons() []string { return []string{reasonReplyTooLong, reasonReplyURL} }

// Redraftable reports whether a stored policy_reasons value is one of
// RedraftableReasons.
func Redraftable(stored string) bool { return slices.Contains(RedraftableReasons(), stored) }

const riskyTLD = `com|net|org|io|ru|me|dev|co|ai|app|xyz|zip|link|click|top|info|biz|site|online|live|shop|store|cloud|tech|space|website|fun|icu|cc|tv|ly|sh|to|gg|fm|gl|be|us|uk|de|fr|es|it|nl|pl|cz|eu|in|id|ua|by|kz|tr|cn|jp|br|mx|ca|au|nz|jobs|agency|careers|career|work|works|team|company|group|consulting|solutions|network|community|recruiting|staffing|hr`

var (
	// Explicit schemes and www hosts are always links.
	explicitURLPattern = regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://\S+|\bwww\.\S+`)
	// ASCII and internationalized bare domains. The punctuation after an IDN
	// is included in the match and trimmed before tech-name comparison.
	// TLDs are a curated list rather than a generic "any 3+ letter suffix"
	// match: a generic match treats any dotted identifier whose final
	// component is 3-24 letters as a domain, which fires on ordinary Go
	// prose (http.Client, context.Context, resume.pdf) far more often than
	// on real links. The list includes recruiting-site TLDs (.jobs,
	// .agency, .careers, ...) alongside the common ccTLD/generic set.
	bareDomainPattern = regexp.MustCompile(`(?i)\b[a-z0-9][a-z0-9-]*(\.[a-z0-9-]+)*\.(` + riskyTLD + `)\b|[\p{L}\p{N}][\p{L}\p{N}-]*(\.[\p{L}\p{N}-]+)*\.(xn--[a-z0-9-]{2,}|рф|укр|бел|срб|мкд|ею|бг|қаз|мон|` + riskyTLD + `)(?:$|[^\p{L}\p{N}])`)
	// Numeric hosts are denied only when they have an unambiguous URL suffix
	// (port or path). This avoids treating four-part versions as links.
	ipv4LinkPattern = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}(?::\d{1,5}|/\S+)`)
)

var techNames = map[string]struct{}{
	"asp.net": {}, "vb.net": {}, "ado.net": {}, "socket.io": {},
	"angular.io": {}, "material.io": {},
}

func containsURL(text string) bool {
	if explicitURLPattern.MatchString(text) {
		return true
	}
	for _, loc := range ipv4LinkPattern.FindAllStringIndex(text, -1) {
		token := text[loc[0]:loc[1]]
		host := token
		if i := strings.IndexAny(host, ":/"); i >= 0 {
			host = host[:i]
		}
		if net.ParseIP(host) != nil {
			return true
		}
	}
	for _, loc := range bareDomainPattern.FindAllStringIndex(text, -1) {
		raw := text[loc[0]:loc[1]]
		host := strings.ToLower(strings.TrimRight(raw, ".,;:!?"))
		if _, ok := techNames[host]; !ok {
			return true
		}
		if loc[1] >= len(text) {
			continue
		}
		suffix := text[loc[1]:]
		switch suffix[0] {
		case '/':
			return true
		case ':':
			if len(suffix) > 1 && suffix[1] >= '0' && suffix[1] <= '9' {
				return true
			}
		case '?', '#':
			if queryOrFragmentHasValue(suffix[1:]) {
				return true
			}
		}
	}
	return false
}

func queryOrFragmentHasValue(s string) bool {
	if s == "" {
		return false
	}
	r, _ := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError {
		return true // malformed UTF-8 is not a safe prose exemption
	}
	return !unicode.IsSpace(r) && !unicode.IsPunct(r)
}

const (
	lbound = `(?:^|[^\p{L}\p{N}])`
	rbound = `(?:$|[^\p{L}\p{N}])`
)

var credentialPatterns = []*regexp.Regexp{
	// Card-like digit runs.
	regexp.MustCompile(`\b(\d[ -]?){12,}\d\b`),
	// Digits before a secret label: "483920 is the code".
	regexp.MustCompile(`(?i)\b\d{4,8}\s*(?:-|—|:)?\s*(?:is\s+|are\s+|это\s+)?(?:the\s+|your\s+|my\s+)?(code|otp|pin|password|passcode|пароль|код)` + rbound),
	// Digits after an unambiguous label, including across one line break.
	regexp.MustCompile(`(?i)` + lbound + `(otp|pin|password|passcode|пароль)[^\p{L}\p{N}][^.!?]{0,19}?\d{4,8}\b`),
	// Bare "код" (Russian) keeps its connector optional. Russian software-
	// error phrasing puts the qualifier before the noun ("код ошибки 4040"),
	// so there is no "код 4040" prose collision to guard against the way
	// English "error code 4040" collides with bare "code".
	regexp.MustCompile(`(?i)` + lbound + `код(?:\s+доступа|\s+подтверждения)?\s*(?:is|:|=|—|-)?\s*\d{4,8}\b`),
	// Bare "code" (English) needs a REQUIRED connector so software prose like
	// "error code 4040" (just whitespace between the label and the number)
	// is not treated as a disclosed OTP.
	regexp.MustCompile(`(?i)\bcode\s*(?:is|:|=|—|-)\s*\d{4,8}\b`),
	// A verification/security-qualified "code" is unambiguous real-world OTP
	// delivery copy even without a connector ("Your verification code
	// 483920"), unlike bare "error code 4040" software prose.
	regexp.MustCompile(`(?i)\b(?:verification|security|confirmation|authentication|access|2fa|two-factor)\s+code\s+\d{4,8}\b`),
	// Seed phrases/mnemonics require an explicit value, not just the topic.
	regexp.MustCompile(`(?i)\b(seed\s*phrase|mnemonic)\b\s*(?:is|:|=|—|-)\s*[\p{L}]+(?:\s+[\p{L}]+){1,23}`),
	// Password/private-key labels require an actual value or numeric secret.
	regexp.MustCompile(`(?i)(?:\b(password|passcode|private\s*key)\b|` + lbound + `парол\p{L}*)\s*(?:is|:|=|—|-)\s*\S{4,}`),
	// Unambiguous machine-credential shapes.
	regexp.MustCompile(`\b(sk-[A-Za-z0-9_-]{16,}|gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|xox[baprs]-[A-Za-z0-9-]{10,}|AKIA[0-9A-Z]{16}|eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{5,})\b|\bBearer\s+[A-Za-z0-9._+/=-]{20,}`),
	// Labelled API keys and access tokens with token-shaped values.
	regexp.MustCompile(`(?i)(?:\b(api[\s_-]?(?:key|token|secret)|access[\s_-]?token|auth[\s_-]?token|bearer[\s_-]?token|refresh[\s_-]?token|secret[\s_-]?key|client[\s_-]?secret)\b|` + lbound + `(?:api[\s-]?токен|токен\s+доступа|секретный\s+ключ|ключ\s+api))\s*(?:is|:|=|—)\s*[A-Za-z0-9._+/=-]{12,}`),
}

var phoneCandidatePattern = regexp.MustCompile(`\+?\(?\d[\d\s().-]{7,}\d`)

func containsCredentialLike(text string) bool {
	for _, re := range credentialPatterns {
		if re.MatchString(text) {
			return true
		}
	}
	return containsPhoneLike(text)
}

func containsPhoneLike(text string) bool {
	for _, candidate := range phoneCandidatePattern.FindAllString(text, -1) {
		digits, groups := phoneDigitsAndGroups(candidate)
		if len(digits) < 10 || len(digits) > 15 {
			continue
		}
		trimmed := strings.TrimSpace(candidate)
		if strings.HasPrefix(trimmed, "+") || strings.ContainsAny(trimmed, "()") {
			return true
		}
		// Two long groups separated only by a dash are usually a salary/range,
		// e.g. 80000-90000. Space-grouped values such as 07700 900123 are
		// common phone numbers and must not use this exemption.
		if len(groups) == 2 && len(groups[0]) >= 4 && len(groups[1]) >= 4 &&
			strings.Contains(trimmed, "-") && !strings.ContainsAny(trimmed, " .()") {
			continue
		}
		// A range where each side is itself thousand-grouped with spaces, e.g.
		// "80 000 - 90 000", is a salary range, not a phone number, even though
		// its leading digit may be 0/8.
		if isSpaceGroupedRange(trimmed) {
			continue
		}
		// NANP 3-3-4 grouping.
		if len(groups) == 3 && len(groups[0]) == 3 && len(groups[1]) == 3 && len(groups[2]) == 4 {
			return true
		}
		// Domestic trunk prefixes cover common Russian, UK, French and similar
		// formats, compact or grouped.
		if digits[0] == '0' || digits[0] == '8' {
			return true
		}
		// An unbroken 10-digit run with no separators at all (e.g.
		// "4155551212") is the classic compact NANP shape and has no trunk
		// digit to key off.
		if len(groups) == 1 && len(digits) == 10 {
			return true
		}
	}
	return false
}

// isSpaceGroupedRange reports whether s is two thousand-grouped numbers
// joined by a dash, e.g. "80 000 - 90 000".
func isSpaceGroupedRange(s string) bool {
	parts := strings.SplitN(s, "-", 2)
	if len(parts) != 2 {
		return false
	}
	return isThousandGrouped(strings.TrimSpace(parts[0])) && isThousandGrouped(strings.TrimSpace(parts[1]))
}

// isThousandGrouped reports whether s is a sequence of space-separated digit
// groups shaped like a thousand-grouped number: a 1-3 digit leading group
// followed by one or more exact 3-digit groups (e.g. "80 000", "1 250 000").
func isThousandGrouped(s string) bool {
	fields := strings.Fields(s)
	if len(fields) < 2 {
		return false
	}
	for _, f := range fields {
		for _, r := range f {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	if len(fields[0]) < 1 || len(fields[0]) > 3 {
		return false
	}
	for _, f := range fields[1:] {
		if len(f) != 3 {
			return false
		}
	}
	return true
}

func phoneDigitsAndGroups(s string) (string, []string) {
	var digits strings.Builder
	var groups []string
	var group strings.Builder
	flush := func() {
		if group.Len() > 0 {
			groups = append(groups, group.String())
			group.Reset()
		}
	}
	for _, r := range s {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
			group.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return digits.String(), groups
}

// Evaluate applies hard denials first, then accumulates approval requirements.
func Evaluate(in Input) Result {
	if in.GlobalKill {
		return deny(DenyGlobalKill, db.ReasonGlobalKill)
	}
	// A worker that accidentally pairs one user's AgentProfile with another
	// user's Conversation must not authorize a reply under the wrong
	// allowlist/blocklist/mode/rate-limit. Both rows carry UserID; fail
	// closed unless they agree. Scoped to ActionTypeReply: owner-facing
	// actions (summary/approval) are not conversation-scoped authorization
	// decisions the same way, and a caller may legitimately have no
	// Conversation row for them at all.
	if in.Action.Type == db.ActionTypeReply &&
		(in.Profile.UserID == 0 || in.Conversation.UserID == 0 || in.Profile.UserID != in.Conversation.UserID) {
		return deny(DenyUserMismatch, "profile and conversation belong to different users")
	}
	// Work from an earlier install revision ran under another assistant or
	// other settings; nothing it produced may act (#1018). Checked before
	// every other rule so no approval can release it.
	// Revision 0 is never a valid input, whatever the profile holds: callers
	// without a job pass the server-verified current revision (#1266).
	if in.InstallRevision == 0 {
		return deny(DenyInstallRevisionMissing, ReasonInstallRevisionMissing)
	}
	if in.InstallRevision != in.Profile.InstallRevision {
		return deny(DenyInstallChanged, ReasonInstallChanged)
	}
	switch in.Profile.Mode {
	case db.AgentModeObserve, db.AgentModeGuarded:
	case db.AgentModeOff:
		return deny(DenyModeOff, "agent mode is off")
	default:
		return deny(DenyModeUnrecognized, "unrecognized agent mode "+strconv.Quote(in.Profile.Mode))
	}
	// Owner-facing actions notify the human, not the recruiter: they encode
	// "tell me what happened," not "reply on my behalf." They must still
	// clear the global kill switch and mode==off above — those are durable,
	// opt-in states the owner deliberately chose — but they are exempt from
	// the autopilot-pause gate below and from every per-conversation gate
	// further down (taken over / closed / paused, or that peer being
	// blocked).
	//
	// autopilot_paused is deliberately NOT one of the gates owner-facing
	// actions must clear: pause is the default state for every brand-new
	// profile, the agent itself can enter it via pause_autopilot, and it is
	// a temporary hold — the owner intends to come back, not opt out for
	// good. Silencing owner notifications on pause would make the product
	// silent-by-default and would let the agent stand itself down without
	// being able to explain why. Kill switch and mode==off remain
	// durable/opt-in states and still deny owner-facing actions unchanged.
	if in.Action.Type == db.ActionTypeOwnerSummary || in.Action.Type == db.ActionTypeOwnerApproval {
		return Result{Decision: Allow, Reasons: []string{"owner-facing action"}}
	}
	switch in.Conversation.State {
	case db.ConversationActive:
	case db.ConversationTakenOver:
		return deny(DenyConvTakenOver, "conversation taken over by owner")
	case db.ConversationClosed:
		return deny(DenyConvClosed, "conversation closed")
	case db.ConversationPaused:
		return deny(DenyConvPaused, "conversation paused")
	default:
		return deny(DenyConvStateUnknown, "unrecognized conversation state "+strconv.Quote(in.Conversation.State))
	}
	if isBlocked(in.Profile.BlockedSenders, in.Conversation.PeerTGID) {
		return deny(DenySenderBlocked, db.ReasonSenderBlocked)
	}
	if reason, out := AudienceExcluded(in.Profile, in.Conversation); out {
		return deny(DenyAudienceExcluded, reason)
	}
	// A draft answering text the sender has since edited or deleted is
	// withdrawn silently: the audit row and /mctl show explain it, and like
	// the conversation gates above it must not trigger the pause alert.
	if in.SourceSuperseded != "" {
		return deny(DenySourceSuperseded, db.SourceSupersededReason(in.SourceSuperseded))
	}
	// Checked AFTER the per-conversation gates and the blocklist, not before
	// them, even though pause is an account-wide state. A denial that
	// reports DenyAutopilotPaused makes internal/agentapi queue an owner
	// alert saying a reply was withheld because autopilot is paused; for a
	// conversation the owner has already taken over, closed or paused — or a
	// peer they blocked — that alert is noise about a reply that would have
	// been denied regardless of the pause. Ordering the durable,
	// conversation-specific refusals first keeps them silent and leaves the
	// pause alert for the case it actually describes (agy P2 on PR #582).
	if in.Profile.AutopilotPaused {
		return deny(DenyAutopilotPaused, ReasonAutopilotPaused)
	}

	switch in.Action.Type {
	case db.ActionTypeReply:
	default:
		return deny(DenyActionTypeUnknown, "unrecognized action type "+strconv.Quote(in.Action.Type))
	}

	// The never tier of the assistant catalog: no mode, budget or owner
	// approval releases an intent on the denylist. The intent is the
	// model's label, so this only removes what the model declares; the
	// content checks below still apply to everything else.
	if denied, ok := allowlistEntry(in.Profile.IntentDenylist, in.Action.Intent); ok {
		return deny(DenyIntentNever, "intent "+strconv.Quote(denied)+" is never sent")
	}

	// Zero means the caller did not echo a peer; the executor uses the DB peer.
	if in.Action.PeerTGID != 0 && in.Action.PeerTGID != in.Conversation.PeerTGID {
		return deny(DenyPeerMismatch, "reply peer does not match conversation")
	}
	// A blank disclosure fails closed unless the owner opted out explicitly:
	// an empty text on its own is treated as misconfiguration, never as
	// consent to send replies without the line.
	if !in.Profile.DisclosureDisabled && strings.TrimSpace(in.Profile.DisclosureText) == "" {
		return deny(DenyNoDisclosure, "no disclosure text configured")
	}
	text := in.Action.Text
	if strings.TrimSpace(text) == "" {
		return deny(DenyEmptyReply, "empty reply")
	}
	maxChars := in.Profile.MaxReplyChars
	if maxChars <= 0 {
		maxChars = 1200
	}
	if maxChars > telegramMaxMessageLen {
		// A misconfigured MAX_REPLY_CHARS above Telegram's own limit would
		// let this length check pass a payload the send RPC itself then
		// rejects with the permanent MESSAGE_TOO_LONG — and the executor
		// treats every send error as transient, so recovery would retry
		// the identical oversized payload forever (Codex finding on #307).
		// Clamp so this check is never looser than what can actually be
		// delivered.
		maxChars = telegramMaxMessageLen
	}
	replyLen := len([]rune(text))
	if disclosure := EffectiveDisclosure(in.Profile); disclosure != "" {
		replyLen += len([]rune(DisclosureSep)) + len([]rune(disclosure))
	}
	if replyLen > maxChars {
		return deny(DenyReplyTooLong, reasonReplyTooLong)
	}
	if containsURL(text) {
		return deny(DenyReplyURL, reasonReplyURL)
	}
	if containsCredentialLike(text) {
		return deny(DenyReplyCredentials, "reply contains credentials-like content")
	}
	// A never field cannot be unblocked by approval, so it is a denial; an
	// after_owner_engaged field before engagement is only an approval gate,
	// and the owner's approval of this exact action is what releases it.
	if in.ProtectedField != nil && in.ProtectedField.Never {
		return deny(DenyReplyNeverField, "reply echoes owner_profile field "+strconv.Quote(in.ProtectedField.Key)+" marked never")
	}

	var reasons []string
	// A private fork runs in observe mode until it is promoted (#1043,
	// #1044), so guarded on an unpromoted fork is observe here too: the mode
	// column alone cannot make a fork auto-send.
	if in.Profile.Mode == db.AgentModeObserve ||
		(in.Profile.Mode == db.AgentModeGuarded && db.IsForkAssistant(in.Profile.AssistantName) && !in.ForkPromoted) {
		reasons = append(reasons, ReasonObserveMode)
	}
	maxTurns := in.Profile.MaxAutonomousTurns
	if maxTurns <= 0 {
		maxTurns = 6
	}
	if in.Conversation.AutonomousTurns >= maxTurns {
		reasons = append(reasons, ReasonTurnBudget)
	}
	allowed, ok := allowlistEntry(in.Profile.IntentAllowlist, in.Action.Intent)
	if !ok {
		reasons = append(reasons, ReasonIntentNotAllowed)
	}
	if overRate(in.RecentAgentSends, in.Profile.MaxMsgsPerMinute, in.Now) {
		reasons = append(reasons, ReasonRateLimit)
	}
	if hours := in.Profile.WorkingHours; hours != "" {
		// Inside the owner's working hours the owner answers personally, so
		// a reply waits for them. A stored value that no longer parses holds
		// every reply rather than letting the assistant act at any time.
		h, err := schedule.ParseStored(hours)
		switch {
		case err != nil:
			reasons = append(reasons, ReasonScheduleUnreadable)
		case h.Contains(in.Now):
			reasons = append(reasons, ReasonWorkingHours)
		}
	}
	if in.ProtectedField != nil {
		reasons = append(reasons, protectedFieldReasonPrefix+strconv.Quote(in.ProtectedField.Key)+protectedFieldReasonSuffix)
	}
	if len(reasons) > 0 {
		return Result{Decision: RequireApproval, Reasons: reasons}
	}
	// Name the allowlist entry that matched, so the audit shows which
	// intent auto-sent (#954). The entry is the operator's configuration;
	// the model's own intent string never goes into the reason.
	return Result{Decision: Allow, Reasons: []string{"guarded: allowlisted " + allowed + " intent"}}
}

// Reasons a guarded reply is held for approval. They are stored joined by
// "; " in agent_actions.policy_reasons, and OwnerHoldReasons turns them into
// the owner's wording for the approval request (#989).
const (
	ReasonObserveMode      = "observe mode: never auto-send"
	ReasonTurnBudget       = "autonomous turn budget exhausted"
	ReasonIntentNotAllowed = "intent not in allowlist"
	ReasonRateLimit        = "rate limit exceeded"
	ReasonWorkingHours     = "within the owner's working hours"
	// ReasonScheduleUnreadable means the stored working hours did not parse.
	ReasonScheduleUnreadable = "working hours unreadable"

	protectedFieldReasonPrefix = "reply echoes owner_profile field "
	protectedFieldReasonSuffix = " before the owner engaged"
)

// OwnerHoldReasons rewrites stored approval reasons (policy_reasons) for the
// owner. Every reason comes from this package, never from the model, so an
// unrecognised one is passed through as stored rather than dropped.
func OwnerHoldReasons(stored string) []string {
	var out []string
	for _, r := range strings.Split(stored, "; ") {
		r = strings.TrimSpace(r)
		switch {
		case r == "":
		case r == ReasonObserveMode:
			out = append(out, "observe mode is on, so every reply needs your approval")
		case r == ReasonTurnBudget:
			out = append(out, "the agent has used up its reply budget for this chat (/mctl continue resets it)")
		case r == ReasonIntentNotAllowed:
			out = append(out, "this kind of reply is not on your auto-send list")
		case r == ReasonRateLimit:
			out = append(out, "the agent already sent the most replies allowed per minute")
		case r == ReasonWorkingHours:
			out = append(out, "it is within your working hours, when you answer yourself")
		case r == ReasonScheduleUnreadable:
			out = append(out, "your working hours could not be read, so every reply waits for you")
		case strings.HasPrefix(r, protectedFieldReasonPrefix) && strings.HasSuffix(r, protectedFieldReasonSuffix):
			key := strings.TrimSuffix(strings.TrimPrefix(r, protectedFieldReasonPrefix), protectedFieldReasonSuffix)
			out = append(out, "it repeats your profile field "+key+" to someone you have not been in touch with yet")
		default:
			out = append(out, r)
		}
	}
	return out
}

func isBlocked(csv string, peerID int64) bool { return containsID(csv, peerID) }

// allowlistEntry returns the allowlist (or denylist) entry matching intent
// (case-insensitively, ignoring surrounding spaces), as configured.
func allowlistEntry(csv, intent string) (string, bool) {
	intent = strings.TrimSpace(intent)
	if intent == "" {
		return "", false
	}
	for _, part := range strings.Split(csv, ",") {
		if part = strings.TrimSpace(part); strings.EqualFold(part, intent) {
			return part, true
		}
	}
	return "", false
}

func overRate(sends []time.Time, maxPerMin int, now time.Time) bool {
	if maxPerMin <= 0 {
		maxPerMin = 2
	}
	windowStart := now.Add(-time.Minute)
	n := 0
	for _, t := range sends {
		if t.After(windowStart) {
			n++
		}
	}
	return n >= maxPerMin
}

func containsID(csv string, id int64) bool {
	if id == 0 || strings.TrimSpace(csv) == "" {
		return false
	}
	target := strconv.FormatInt(id, 10)
	for _, part := range strings.Split(csv, ",") {
		if strings.TrimSpace(part) == target {
			return true
		}
	}
	return false
}

// Audience classes an assistant install may leave out.
const (
	AudienceContacts      = "contacts"
	AudienceNonContacts   = "non_contacts"
	AudienceNewChats      = "new_chats"
	AudienceExistingChats = "existing_chats"
)

// ValidAudienceExcludes checks a stored excludes CSV: only known classes,
// never both halves of a pair (that answers nobody), and chat-age classes
// only when an install time exists to judge them against.
func ValidAudienceExcludes(csv string, installed bool) error {
	ex := map[string]bool{}
	for _, part := range strings.Split(csv, ",") {
		part = strings.TrimSpace(part)
		switch part {
		case "":
			continue
		case AudienceContacts, AudienceNonContacts, AudienceNewChats, AudienceExistingChats:
			ex[part] = true
		default:
			return fmt.Errorf("unknown audience class %q", part)
		}
	}
	if ex[AudienceContacts] && ex[AudienceNonContacts] {
		return errors.New("contacts and non_contacts are both excluded, so the assistant would answer nobody")
	}
	if ex[AudienceNewChats] && ex[AudienceExistingChats] {
		return errors.New("new_chats and existing_chats are both excluded, so the assistant would answer nobody")
	}
	if (ex[AudienceNewChats] || ex[AudienceExistingChats]) && !installed {
		return errors.New("new_chats and existing_chats need an assistant install to judge chats against")
	}
	return nil
}

// AudienceExcluded reports whether the conversation falls in an audience
// class the profile leaves out, with the reason. The listener calls it
// before a message becomes a job, and Evaluate again for every proposal and
// send, so a peer that drops out of the audience mid-conversation gets no
// further replies.
//
// A chat is existing when it began before the assistant was installed, or
// the peer is a contact; every other chat is new. "Began" is judged by
// Telegram's history as well as by the local row, which is only as old as
// the first message the listener saw (#1647). Anything the decision needs
// but cannot see excludes rather than admits: an unknown contact status, a
// history never read, no install time, or an unrecognised class.
func AudienceExcluded(p db.AgentProfile, c db.Conversation) (string, bool) {
	ex := map[string]bool{}
	for _, part := range strings.Split(p.AudienceExcludes, ",") {
		if part = strings.TrimSpace(part); part != "" {
			ex[part] = true
		}
	}
	if len(ex) == 0 {
		return "", false
	}
	for class := range ex {
		switch class {
		case AudienceContacts, AudienceNonContacts, AudienceNewChats, AudienceExistingChats:
		default:
			return "audience setting unreadable", true
		}
	}
	known := c.PeerContact == db.PeerContactYes || c.PeerContact == db.PeerContactNo
	contact := c.PeerContact == db.PeerContactYes
	if ex[AudienceContacts] || ex[AudienceNonContacts] {
		switch {
		case !known:
			return db.AudienceReasonPrefix + "contact status unknown", true
		case contact && ex[AudienceContacts]:
			return db.AudienceReasonPrefix + "contacts" + db.AudienceExcludedSuffix, true
		case !contact && ex[AudienceNonContacts]:
			return db.AudienceReasonPrefix + "non-contacts" + db.AudienceExcludedSuffix, true
		}
	}
	if ex[AudienceNewChats] || ex[AudienceExistingChats] {
		if p.AssistantInstalledAt.IsZero() {
			return db.AudienceReasonPrefix + "no install time to judge new chats against", true
		}
		existing := contact || BeganBeforeInstall(p, c)
		switch {
		case existing && ex[AudienceExistingChats]:
			return db.AudienceReasonPrefix + "existing chats" + db.AudienceExcludedSuffix, true
		case !existing && !known:
			// Only a contact makes a chat begun after the install existing;
			// without the contact status the class cannot be told.
			return db.AudienceReasonPrefix + "contact status unknown", true
		case !existing && !HistoryClearBeforeInstall(p, c):
			return db.AudienceReasonPrefix + "chat history unknown", true
		case !existing && ex[AudienceNewChats]:
			return db.AudienceReasonPrefix + "new chats" + db.AudienceExcludedSuffix, true
		}
	}
	return "", false
}

// BeganBeforeInstall reports evidence that the chat predates the assistant
// install: the conversation row or a message in Telegram's history is older.
// Telegram dates have second resolution, so the comparison does too.
func BeganBeforeInstall(p db.AgentProfile, c db.Conversation) bool {
	installed := p.AssistantInstalledAt.Truncate(time.Second)
	older := func(t time.Time) bool { return !t.IsZero() && t.Before(installed) }
	return older(c.CreatedAt) || older(c.PriorMessageAt)
}

// HistoryClearBeforeInstall reports that Telegram's history was read up to
// the install and held no message.
func HistoryClearBeforeInstall(p db.AgentProfile, c db.Conversation) bool {
	return !c.HistoryClearBefore.IsZero() &&
		!c.HistoryClearBefore.Truncate(time.Second).Before(p.AssistantInstalledAt.Truncate(time.Second))
}

// NeedsHistoryCheck reports that the audience setting depends on whether the
// chat is new and neither the peer's contact status, the row nor an earlier
// history read settles it.
func NeedsHistoryCheck(p db.AgentProfile, c db.Conversation) bool {
	if p.AssistantInstalledAt.IsZero() || c.PeerContact == db.PeerContactYes {
		return false
	}
	asks := false
	for _, part := range strings.Split(p.AudienceExcludes, ",") {
		part = strings.TrimSpace(part)
		asks = asks || part == AudienceNewChats || part == AudienceExistingChats
	}
	return asks && !BeganBeforeInstall(p, c) && !HistoryClearBeforeInstall(p, c)
}
