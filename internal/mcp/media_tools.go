package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"time"

	gotdtelegram "github.com/gotd/td/telegram"
	mcplib "github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
	"github.com/mctlhq/mctl-telegram/internal/auth"
	"github.com/mctlhq/mctl-telegram/internal/telegram"
)

// prepareGetMediaResult is the success payload of prepare_get_media.
type prepareGetMediaResult struct {
	ConfirmationID string    `json:"confirmation_id"`
	PeerRedacted   string    `json:"peer_redacted"`
	MessageID      int       `json:"message_id"`
	MediaType      string    `json:"media_type"`
	MimeType       string    `json:"mime_type,omitempty"`
	FileName       string    `json:"file_name,omitempty"`
	Size           int64     `json:"size,omitempty"`
	ExpiresAt      time.Time `json:"expires_at"`
}

// getMediaResult is the success payload of get_media.
type getMediaResult struct {
	MediaType string `json:"media_type"`
	MimeType  string `json:"mime_type,omitempty"`
	FileName  string `json:"file_name,omitempty"`
	Size      int64  `json:"size"`
	Data      string `json:"data"` // standard base64
	// DataOmittedFromText is true only when Data was replaced by a
	// placeholder in the text content block (issue #705,
	// MEDIA_TEXT_INLINE_CAP_BYTES exceeded) — absent (omitempty) otherwise.
	DataOmittedFromText bool `json:"data_omitted_from_text,omitempty"`
}

// sendMediaFetchTimeout bounds a send_media file_url fetch, mirroring the
// 60s cap toolGetMedia uses for downloads.
const sendMediaFetchTimeout = 60 * time.Second

// maxCaptionLen mirrors Telegram's documented media-caption limit (1024
// characters — shorter than the 4096-character plain message-text limit
// send_message operates under). Applied defensively client-side, rather than
// relying on Telegram's own MEDIA_CAPTION_TOO_LONG error.
const maxCaptionLen = 1024

func (s *Server) toolPrepareGetMedia() (mcplib.Tool, mcpserver.ToolHandlerFunc) {
	tool := mcplib.NewTool("prepare_get_media",
		mcplib.WithTitleAnnotation("Read media details"),
		mcplib.WithReadOnlyHintAnnotation(true),
		mcplib.WithDestructiveHintAnnotation(false),
		mcplib.WithOpenWorldHintAnnotation(true),
		outputSchema[prepareGetMediaResult](),
		mcplib.WithDescription(`Read the details of a message's media without downloading it: type, MIME type, file name and size.

The result also carries confirmation_id, a lookup handle valid for 10 minutes and one
download. get_media accepts it for the same (peer, message_id) to skip a second lookup;
get_media works without it too.
A single media item is not a channel feed, so no sponsored messages come with it. When the server operator has switched broadcast channel content off, media in broadcast channels is refused.

Inputs (required): peer, message_id.
Output: {confirmation_id, peer_redacted, message_id, media_type, mime_type, file_name, size, expires_at}.`),
		mcplib.WithString("peer",
			mcplib.Required(),
			mcplib.Description("Peer containing the message (@username or user/chat/channel id)."),
		),
		mcplib.WithNumber("message_id",
			mcplib.Required(),
			mcplib.Description("ID of the message whose media to prepare."),
		),
	)
	handler := func(ctx context.Context, req mcplib.CallToolRequest) (*mcplib.CallToolResult, error) {
		startedAt := time.Now()
		id := auth.From(ctx)
		if err := requireScope(id, "telegram:messages:read"); err != nil {
			return mcplib.NewToolResultError(err.Error()), nil
		}
		args := req.GetArguments()
		peer := stringArg(args, "peer", "")
		messageID := intArg(args, "message_id", 0)
		if peer == "" || messageID == 0 {
			return mcplib.NewToolResultError("peer and message_id are required"), nil
		}
		if s.Hub != nil {
			mode, err := s.Store.GetAccountMode(ctx, id.UserID)
			if err == nil && mode == "local" {
				args["broadcast_content"] = bool(s.BroadcastContent)
				res, err2 := s.bridgeCall(ctx, id, "prepare_get_media", args)
				s.audit(ctx, id, "prepare_get_media", telegram.RedactPeer(peer), bridgeResultErr(res), startedAt, "local")
				return res, err2
			}
		}

		confID, mediaInfo, expiresAt, res := s.lookupMedia(ctx, id, "prepare_get_media", peer, messageID, startedAt)
		if res != nil {
			return res, nil
		}
		return jsonResult(prepareGetMediaResult{
			ConfirmationID: confID,
			PeerRedacted:   telegram.RedactPeer(peer),
			MessageID:      messageID,
			MediaType:      mediaInfo.MediaType,
			MimeType:       mediaInfo.MimeType,
			FileName:       mediaInfo.FileName,
			Size:           mediaInfo.Size,
			ExpiresAt:      expiresAt.UTC(),
		})
	}
	return tool, handler
}

// lookupMedia reads a message's media location and details and records a
// single-use lookup handle for get_media. prepare_get_media returns the
// handle; get_media called without one runs the lookup itself. On failure
// it returns the tool result to send back.
func (s *Server) lookupMedia(ctx context.Context, id *auth.Identity, tool, peer string, messageID int, startedAt time.Time) (string, *telegram.MediaInfo, time.Time, *mcplib.CallToolResult) {
	var ref *MediaDownloadRef
	var mediaInfo *telegram.MediaInfo
	err := s.borrowWithRetry(ctx, tool, id.UserID, func(ctx context.Context, c *gotdtelegram.Client) error {
		info, loc, err := telegram.PrepareMediaRef(ctx, c, peer, messageID, s.PeerCache, id.UserID, s.BroadcastContent)
		if err != nil {
			return err
		}
		mediaInfo = info
		ref = &MediaDownloadRef{
			Peer:      peer,
			MessageID: messageID,
			MediaType: info.MediaType,
			MimeType:  info.MimeType,
			FileName:  info.FileName,
			Size:      info.Size,
			Location:  *loc,
		}
		return nil
	})
	// get_media audits its own download; its lookup is audited only when
	// it fails, so one successful call leaves one row.
	if tool != "get_media" || err != nil {
		s.audit(ctx, id, tool, telegram.RedactPeer(peer), err, startedAt)
	}
	if err != nil {
		if errors.Is(err, telegram.ErrPoolFull) {
			return "", nil, time.Time{}, mcplib.NewToolResultError("server at session capacity — try again later")
		}
		if errors.Is(err, telegram.ErrBroadcastContent) {
			hintReason(ctx, ReasonRefused)
		}
		return "", nil, time.Time{}, toolErr("%s: %v", tool, err)
	}

	conf, cerr := s.Confirms.Issue(id.UserID, "media", HashMediaPayload(peer, int64(messageID)))
	if cerr != nil {
		return "", nil, time.Time{}, toolErr("%s: %v", tool, cerr)
	}
	s.MediaStore.Set(conf.ID, ref)
	return conf.ID, mediaInfo, conf.ExpiresAt, nil
}

// bridgeMediaLookup runs prepare_get_media on the caller's Local Bridge
// device and returns the handle it issued, or the tool result to send back
// when the lookup failed.
func (s *Server) bridgeMediaLookup(ctx context.Context, id *auth.Identity, peer string, messageID int) (string, *mcplib.CallToolResult) {
	res, err := s.bridgeCall(ctx, id, "prepare_get_media", map[string]any{
		"peer": peer, "message_id": messageID, "broadcast_content": bool(s.BroadcastContent),
	})
	if err != nil {
		return "", toolErr("get_media: %v", err)
	}
	if res == nil || res.IsError {
		return "", res
	}
	var out struct {
		ConfirmationID string `json:"confirmation_id"`
	}
	if sc, ok := res.StructuredContent.(map[string]any); ok {
		out.ConfirmationID, _ = sc["confirmation_id"].(string)
	}
	if out.ConfirmationID == "" {
		for _, c := range res.Content {
			if tc, ok := c.(mcplib.TextContent); ok && json.Unmarshal([]byte(tc.Text), &out) == nil && out.ConfirmationID != "" {
				break
			}
		}
	}
	if out.ConfirmationID == "" {
		return "", toolErr("get_media: the Local Bridge device returned no media handle")
	}
	return out.ConfirmationID, nil
}

// getMediaDownloader is get_media's Telegram download, a variable so tests can
// make it fail without a Telegram client.
var getMediaDownloader = func(s *Server, ctx context.Context, userID int64, ref *MediaDownloadRef) ([]byte, error) {
	var buf []byte
	err := s.borrowWithRetry(ctx, "get_media", userID, func(ctx context.Context, c *gotdtelegram.Client) error {
		var derr error
		buf, _, derr = telegram.DownloadMediaSized(ctx, c, ref.Location, s.MediaDownloadMaxBytes, ref.Size)
		return derr
	})
	return buf, err
}

func (s *Server) toolGetMedia() (mcplib.Tool, mcpserver.ToolHandlerFunc) {
	tool := mcplib.NewTool("get_media",
		mcplib.WithTitleAnnotation("Download media from a Telegram message"),
		mcplib.WithReadOnlyHintAnnotation(true),
		mcplib.WithDestructiveHintAnnotation(false),
		mcplib.WithOpenWorldHintAnnotation(true),
		outputSchema[getMediaResult](),
		mcplib.WithDescription(`Download media bytes for a Telegram message identified by (peer, message_id).

confirmation_id is optional: the handle prepare_get_media returned for the same
(peer, message_id), which reuses its lookup. A handle is used once; a concurrent retry with the
same handle receives an 'in progress' response.

Returns the raw bytes encoded as standard base64 in the "data" field. Maximum download
size is controlled by MEDIA_DOWNLOAD_MAX_BYTES (default 20 MiB).

Above MEDIA_TEXT_INLINE_CAP_BYTES (default 1 MiB) of encoded data, the bytes are
returned in structuredContent only: the text content block instead carries a
placeholder naming the omitted byte count, and "data_omitted_from_text" is set to
true. When the call is refused for being at the server's concurrent media-download
capacity (MEDIA_MAX_CONCURRENT), a confirmation_id passed in remains valid for a retry.

Inputs (required): peer, message_id. Optional: confirmation_id.
Output: {media_type, mime_type, file_name, size, data}.`),
		mcplib.WithString("peer",
			mcplib.Required(),
			mcplib.Description("Peer containing the message."),
		),
		mcplib.WithNumber("message_id",
			mcplib.Required(),
			mcplib.Description("ID of the message whose media to download."),
		),
		mcplib.WithString("confirmation_id",
			mcplib.Description("Optional lookup handle from prepare_get_media for the same peer and message_id."),
		),
	)
	handler := func(ctx context.Context, req mcplib.CallToolRequest) (*mcplib.CallToolResult, error) {
		startedAt := time.Now()
		id := auth.From(ctx)
		if err := requireScope(id, "telegram:messages:read"); err != nil {
			return mcplib.NewToolResultError(err.Error()), nil
		}
		args := req.GetArguments()
		peer := stringArg(args, "peer", "")
		messageID := intArg(args, "message_id", 0)
		confID := stringArg(args, "confirmation_id", "")
		if peer == "" || messageID == 0 {
			return mcplib.NewToolResultError("peer and message_id are required"), nil
		}
		if s.Hub != nil {
			mode, err := s.Store.GetAccountMode(ctx, id.UserID)
			if err == nil && mode == "local" {
				if confID == "" {
					// A Local Bridge device keeps its own lookup handles, so
					// the lookup runs on the device first, as it always has.
					var res *mcplib.CallToolResult
					confID, res = s.bridgeMediaLookup(ctx, id, peer, messageID)
					if res != nil {
						s.audit(ctx, id, "get_media", telegram.RedactPeer(peer), bridgeResultErr(res), startedAt, "local")
						return res, nil
					}
					args["confirmation_id"] = confID
				}
				res, err2 := s.bridgeCall(ctx, id, "get_media", args)
				s.audit(ctx, id, "get_media", telegram.RedactPeer(peer), bridgeResultErr(res), startedAt, "local")
				return res, err2
			}
		}

		if confID == "" {
			var res *mcplib.CallToolResult
			confID, _, _, res = s.lookupMedia(ctx, id, "get_media", peer, messageID, startedAt)
			if res != nil {
				return res, nil
			}
		}
		if _, cerr := s.Confirms.Claim(confID, id.UserID, HashMediaPayload(peer, int64(messageID))); cerr != nil {
			claimReason := claimFailureReason(cerr)
			s.auditRefusal(ctx, id, "get_media", telegram.RedactPeer(peer), cerr, startedAt, claimReason)
			if !errors.Is(cerr, ErrConfirmationInFlight) {
				// Claim already dropped (or never held) the ConfirmStore entry
				// for every other failure mode — drop the matching MediaStore
				// ref too so an expired or invalid probe doesn't leak it
				// indefinitely. Never touch it on ErrConfirmationInFlight: that
				// means a concurrent download legitimately owns this id.
				s.MediaStore.Delete(confID)
			}
			switch {
			case errors.Is(cerr, ErrConfirmationMismatch):
				return mcplib.NewToolResultError("confirmation_id was issued for a different (peer, message_id) — re-run prepare_get_media"), nil
			case errors.Is(cerr, ErrConfirmationWrongUser):
				return mcplib.NewToolResultError("confirmation_id belongs to another identity"), nil
			case errors.Is(cerr, ErrConfirmationInFlight):
				return mcplib.NewToolResultError("download already in progress for this confirmation_id — retry shortly"), nil
			default:
				return mcplib.NewToolResultError("confirmation_id not found, expired, or already used"), nil
			}
		}
		// Release the confirmation and media ref once we're done with them.
		// released tracks whether that already happened via the cancellation
		// branch below so the defer doesn't double-release; on every other
		// path (missing/oversized ref, real download error, success) the
		// defer's Finalize+Delete is what actually cleans up.
		released := false
		defer func() {
			if !released {
				s.Confirms.Finalize(confID)
				s.MediaStore.Delete(confID)
			}
		}()

		ref := s.MediaStore.Get(confID)
		if ref == nil {
			s.auditRefusal(ctx, id, "get_media", telegram.RedactPeer(peer), fmt.Errorf("media ref expired"), startedAt, ReasonNotFound)
			return toolErr("media reference expired or missing — re-run prepare_get_media"), nil
		}

		if ref.Size > 0 && s.MediaDownloadMaxBytes > 0 && ref.Size > s.MediaDownloadMaxBytes {
			err := fmt.Errorf("file size %d bytes exceeds the %d-byte download cap", ref.Size, s.MediaDownloadMaxBytes)
			s.audit(ctx, id, "get_media", telegram.RedactPeer(peer), err, startedAt)
			// The file is over this server's limit: the service worked, so the
			// refusal is the caller's and stays out of the availability SLI.
			hintReason(ctx, ReasonInvalidArgument)
			return toolErr("file size %d bytes exceeds the %d-byte download cap", ref.Size, s.MediaDownloadMaxBytes), nil
		}

		// issue #705: admission gate on concurrent media downloads, acquired
		// after the confirmation is claimed (above) and before the actual
		// download call, released via defer so the slot is held through
		// response construction too. A nil s.mediaGate (MEDIA_MAX_CONCURRENT=0
		// or unset) imposes no limit. On refusal the confirmation is released
		// via Unclaim, exactly like the download-timeout branch below, so the
		// confirmation_id remains usable for a retry.
		if gerr := s.mediaGate.acquire(ctx); gerr != nil {
			s.Confirms.Unclaim(confID)
			released = true
			return s.mediaGateRefused(ctx, id, "get_media", telegram.RedactPeer(peer), gerr, startedAt), nil
		}
		defer s.mediaGate.release()

		downloadCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		buf, dlErr := getMediaDownloader(s, downloadCtx, id.UserID, ref)
		s.audit(ctx, id, "get_media", telegram.RedactPeer(peer), dlErr, startedAt)
		if dlErr != nil {
			if errors.Is(dlErr, context.Canceled) || errors.Is(dlErr, context.DeadlineExceeded) {
				// The download was aborted by cancellation (client disconnect
				// or the caller's own transport-level timeout) or by our own
				// 60s cap — not a terminal failure of the operation itself.
				// Release the in-flight hold but keep the confirmation and
				// media ref alive so a retry with the same confirmation_id
				// can pick the download back up instead of being told
				// "not found".
				s.Confirms.Unclaim(confID)
				released = true
				return mcplib.NewToolResultError("download did not complete in time — retry with the same confirmation_id"), nil
			}
			if telegram.FloodWaitSeconds(dlErr) > 0 {
				// Telegram asked to wait, so nothing about the download
				// failed for good: keep the confirmation for the retry.
				s.Confirms.Unclaim(confID)
				released = true
				return borrowErrResult(ctx, "get_media", dlErr), nil
			}
			if errors.Is(dlErr, telegram.ErrPoolFull) {
				return mcplib.NewToolResultError("server at session capacity — try again later"), nil
			}
			if errors.Is(dlErr, telegram.ErrDownloadCapExceeded) {
				// Same refusal as the declared-size check above, found late.
				hintReason(ctx, ReasonInvalidArgument)
			}
			return toolErr("get_media: %v", dlErr), nil
		}
		// issue #705: encode into a local, then drop the raw buffer before
		// constructing the result, so raw and base64 copies of the same file
		// are not both reachable while the response is built/marshalled.
		dataB64 := base64.StdEncoding.EncodeToString(buf)
		size := int64(len(buf))
		buf = nil
		mediaBytes := int64(len(dataB64))
		result := getMediaResult{
			MediaType: ref.MediaType,
			MimeType:  ref.MimeType,
			FileName:  ref.FileName,
			Size:      size,
			Data:      dataB64,
		}
		if s.mediaTextOmitted(mediaBytes) {
			result.DataOmittedFromText = true
		}
		return s.mediaJSONResult(result, mediaBytes, func() any { return getMediaTextView(result) })
	}
	return tool, handler
}

func (s *Server) toolSendMedia() (mcplib.Tool, mcpserver.ToolHandlerFunc) {
	tool := mcplib.NewTool("send_media",
		mcplib.WithTitleAnnotation("Send Telegram Media"),
		// Annotations describe the worst-case real behavior, same rationale as
		// send_message: the server-side gate, not the annotation, is what keeps
		// tg.mctl.ai in dry-run by default.
		mcplib.WithReadOnlyHintAnnotation(false),
		mcplib.WithDestructiveHintAnnotation(true),
		mcplib.WithOpenWorldHintAnnotation(true),
		outputSchema[telegram.SendMediaResult](),
		mcplib.WithDescription(`Send a photo, video, document, animation (gif), or voice note to a Telegram peer, with an optional caption.

Draft-by-default: like send_message, media is sent for real only when the server send gate
is fully open (ALLOW_SEND=true, the telegram:messages:send scope, and per-account
send_enabled=true). Otherwise this returns a dry-run preview (sent=false) with a dry_reason —
nothing is fetched, decoded, or sent. The result's "sent" field tells you which happened.

Inputs (required):
  peer       — "@username", "user:<id>", "chat:<id>", or "channel:<id>".
  media_type — one of "photo", "video", "document", "animation", "voice". animation (gif) is
               sent as a distinct type from video. voice is a Telegram voice note (OGG/Opus
               waveform player), not a file attachment.
  Exactly one of:
    file_url    — an HTTPS URL this server fetches and re-uploads. Must resolve to a public
                  address; loopback, link-local, and private-range addresses are refused.
    file_base64 — standard base64-encoded file bytes.
    file_path   — a path under the Local Bridge media allowlist. Hosted accounts cannot use
                  this: the server never reads the local disk. The daemon reads only files
                  inside MCTL_MEDIA_DIR (default ~/.config/mctl-telegram-local/media).
                  file_path is only supported on Linux and macOS; on Windows use file_base64.

Inputs (optional):
  caption          — text attached to the media (truncated to Telegram's ~1024-char caption limit).
  file_name        — REQUIRED when media_type="document" and file_base64 is the source; optional
                     display name for the other media types. Derived from file_path when omitted.
  duration_seconds — optional duration for voice notes (shown on the Telegram player),
                     0–86400. Ignored for other media types.

Both the file_url fetch and the file_base64 decode are capped by MEDIA_UPLOAD_MAX_BYTES
(default 20 MiB) and are only ever performed on the real-send path — a draft or gate-denied
call never fetches a URL, decodes base64, or reads file_path. Voice notes must already be
OGG/Opus; the server does not transcode.`),
		mcplib.WithString("peer",
			mcplib.Required(),
			mcplib.Description("Peer to send to."),
		),
		mcplib.WithString("media_type",
			mcplib.Required(),
			mcplib.Description(`One of "photo", "video", "document", "animation", "voice".`),
		),
		mcplib.WithString("file_url",
			mcplib.Description("HTTPS URL to fetch and send. Exactly one of file_url/file_base64/file_path is required."),
		),
		mcplib.WithString("file_base64",
			mcplib.Description("Standard base64-encoded file bytes. Exactly one of file_url/file_base64/file_path is required."),
		),
		mcplib.WithString("file_path",
			mcplib.Description("Local-Bridge-only path under the media allowlist. file_path is only supported on Linux and macOS; on Windows use file_base64. Exactly one of file_url/file_base64/file_path is required."),
		),
		mcplib.WithString("caption",
			mcplib.Description("Optional caption text for the media."),
		),
		mcplib.WithString("file_name",
			mcplib.Description(`Required when media_type="document" and file_base64 is used; optional display name otherwise.`),
		),
		mcplib.WithNumber("duration_seconds",
			mcplib.Description("Optional duration for voice notes, in seconds (0-86400). Ignored for other media types."),
		),
	)
	handler := func(ctx context.Context, req mcplib.CallToolRequest) (*mcplib.CallToolResult, error) {
		startedAt := time.Now()
		id := auth.From(ctx)
		// Checked eagerly, ahead of gate evaluation and any I/O — a deliberate
		// strengthening over send_message's pattern (which only checks the
		// scope deep inside evaluateSendGate). send_media has an extra
		// externally-triggerable I/O step (file_url) send_message doesn't, so a
		// caller lacking the scope must never reach it.
		if err := requireScope(id, "telegram:messages:send"); err != nil {
			return mcplib.NewToolResultError(err.Error()), nil
		}
		args := req.GetArguments()
		peer := stringArg(args, "peer", "")
		mediaType := stringArg(args, "media_type", "")
		fileURL := stringArg(args, "file_url", "")
		fileB64 := stringArg(args, "file_base64", "")
		filePath := stringArg(args, "file_path", "")
		caption := truncate(stringArg(args, "caption", ""), maxCaptionLen)
		fileName := stringArg(args, "file_name", "")
		durationSeconds := intArg(args, "duration_seconds", 0)

		if peer == "" {
			return mcplib.NewToolResultError("peer is required"), nil
		}
		if !telegram.ValidMediaTypes[mediaType] {
			return mcplib.NewToolResultError(`media_type must be one of "photo", "video", "document", "animation", "voice"`), nil
		}
		sources := 0
		if fileURL != "" {
			sources++
		}
		if fileB64 != "" {
			sources++
		}
		if filePath != "" {
			sources++
		}
		if sources != 1 {
			return mcplib.NewToolResultError("exactly one of file_url, file_base64, and file_path is required"), nil
		}
		if fileName == "" && filePath != "" {
			fileName = filepath.Base(filePath)
		}
		if mediaType == "document" && fileB64 != "" && fileName == "" {
			return mcplib.NewToolResultError(`file_name is required when media_type is "document" and file_base64 is used`), nil
		}
		if durationSeconds < 0 || durationSeconds > 86400 {
			return mcplib.NewToolResultError("duration_seconds must be between 0 and 86400"), nil
		}

		peerRedacted := telegram.RedactPeer(peer)
		canSend, dryReason := evaluateSendGate(ctx, s.Store, id, s.AllowSend, s.reviewerGateFor("send_media", peer))
		if dryReason == reasonReviewerWriteRefused {
			// The reviewer's refusal is an error, never a preview.
			s.auditRefusal(ctx, id, "send_media:blocked", peerRedacted, errors.New(dryReason), startedAt, ReasonRefused)
			return mcplib.NewToolResultError(reviewerRefusalText("send_media")), nil
		}
		if canSend {
			if blocked, r := evaluateDirectSendLimiter(s.Limiter, id, peer); blocked {
				canSend = false
				dryReason = r
			}
		}
		if !canSend {
			// Draft-by-default: when the gate denies, return a successful
			// dry-run preview (not an error) without fetching file_url or
			// decoding file_base64 — a denied call must perform no meaningful
			// I/O. Resolving the byte source only happens in the real-send
			// branch below.
			s.audit(ctx, id, "send_media:draft", peerRedacted, nil, startedAt)
			result, _ := telegram.SendMedia(ctx, nil, peer, mediaType, nil, fileName, "", caption, false, s.withSendDisabledHint(id, dryReason), nil, 0, durationSeconds)
			return jsonResult(result)
		}

		if s.Hub != nil {
			accountMode, modeErr := s.Store.GetAccountMode(ctx, id.UserID)
			if modeErr == nil && accountMode == "local" {
				// Gates passed server-side; signal the daemon to really send —
				// same mode-injection contract send_message relies on.
				args["mode"] = "send"
				res, err2 := s.bridgeCall(ctx, id, "send_media", args)
				s.audit(ctx, id, "send_media:via-bridge", peerRedacted, bridgeResultErr(res), startedAt, "local")
				return res, err2
			}
		}

		// Hosted mode, real send: this is the ONLY branch that fetches
		// file_url or decodes file_base64. file_path is a Local Bridge
		// primitive — reading it here would pair an arbitrary host path
		// with an arbitrary peer.
		if filePath != "" {
			err := fmt.Errorf("file_path is only available through Local Bridge")
			s.audit(ctx, id, "send_media:sent", peerRedacted, err, startedAt)
			return toolErr("send_media: %v", err), nil
		}
		data, mimeType, resolveErr := s.resolveSendMediaBytes(ctx, fileURL, fileB64)
		if resolveErr != nil {
			s.audit(ctx, id, "send_media:sent", peerRedacted, resolveErr, startedAt)
			return toolErr("send_media: %v", resolveErr), nil
		}

		var result *telegram.SendMediaResult
		err := s.borrowWithRetry(ctx, "send_media", id.UserID, func(ctx context.Context, c *gotdtelegram.Client) error {
			var inner error
			result, inner = telegram.SendMedia(ctx, c, peer, mediaType, data, fileName, mimeType, caption, true, "", s.PeerCache, id.UserID, durationSeconds)
			return inner
		})
		s.audit(ctx, id, "send_media:sent", peerRedacted, err, startedAt)
		if err != nil {
			return borrowErrResult(ctx, "send_media", err), nil
		}
		return jsonResult(result)
	}
	return tool, handler
}

// resolveSendMediaBytes decodes file_base64 or fetches file_url (SSRF-guarded),
// enforcing s.MediaUploadMaxBytes before returning. Exactly one of fileURL/
// fileB64 is non-empty — the caller has already validated that. Only ever
// called from send_media's real-send branch.
func (s *Server) resolveSendMediaBytes(ctx context.Context, fileURL, fileB64 string) ([]byte, string, error) {
	if fileB64 != "" {
		data, err := base64.StdEncoding.DecodeString(fileB64)
		if err != nil {
			return nil, "", fmt.Errorf("file_base64: invalid base64: %w", err)
		}
		if s.MediaUploadMaxBytes > 0 && int64(len(data)) > s.MediaUploadMaxBytes {
			return nil, "", fmt.Errorf("file_base64 decodes to %d bytes, exceeding the %d-byte upload cap", len(data), s.MediaUploadMaxBytes)
		}
		return data, http.DetectContentType(data[:min(512, len(data))]), nil
	}
	fetchCtx, cancel := context.WithTimeout(ctx, sendMediaFetchTimeout)
	defer cancel()
	data, mimeType, err := telegram.FetchGuardedURL(fetchCtx, fileURL, s.MediaUploadMaxBytes, sendMediaFetchTimeout)
	if err != nil {
		return nil, "", fmt.Errorf("file_url: %w", err)
	}
	return data, mimeType, nil
}

// claimFailureReason classifies a ConfirmStore.Claim failure. Case order is
// load-bearing: Claim returns joined errors such as
// errors.Join(ErrConfirmationWrongUser, ErrConfirmationInFlight), and the
// mismatch/wrong-user checks must win so those read as confirmation_rejected.
func claimFailureReason(cerr error) string {
	switch {
	case errors.Is(cerr, ErrConfirmationMismatch), errors.Is(cerr, ErrConfirmationWrongUser):
		return ReasonConfirmationRejected
	case errors.Is(cerr, ErrConfirmationInFlight):
		return ReasonRefused
	default:
		return ReasonNotFound
	}
}
