package telegram

import (
	"context"
	"fmt"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/downloader"
	"github.com/gotd/td/tg"
)

// DefaultMediaDownloadMaxBytes is the fallback per-download byte cap used when
// no explicit cap is configured (hosted: MEDIA_DOWNLOAD_MAX_BYTES; local
// bridge daemon: always this value).
const DefaultMediaDownloadMaxBytes int64 = 20971520 // 20 MiB

// MediaFileLocation identifies a downloadable Telegram file (document or
// photo) plus the access credentials Telegram requires to fetch it. The
// AccessHash and FileReference fields are secrets in the MTProto sense — they
// must never be returned to MCP clients, only held server-side between
// prepare_get_media and get_media.
type MediaFileLocation struct {
	IsDocument    bool
	DocID         int64
	PhotoID       int64
	AccessHash    int64
	FileReference []byte
	ThumbSize     string // photo only: type code of the size to download
}

func (l MediaFileLocation) inputLocation() tg.InputFileLocationClass {
	if l.IsDocument {
		return &tg.InputDocumentFileLocation{
			ID:            l.DocID,
			AccessHash:    l.AccessHash,
			FileReference: l.FileReference,
			ThumbSize:     "",
		}
	}
	return &tg.InputPhotoFileLocation{
		ID:            l.PhotoID,
		AccessHash:    l.AccessHash,
		FileReference: l.FileReference,
		ThumbSize:     l.ThumbSize,
	}
}

// PrepareMediaRef fetches message messageID from peer and extracts its media
// metadata and file location. Channel/supergroup peers are routed through
// channels.getMessages (messages.getMessages cannot see channel messages);
// everything else goes through messages.getMessages. Returns an error when
// the message does not exist or carries no downloadable media (web pages,
// contacts, locations, polls have MediaInfo but no file to fetch). With bc
// off, a broadcast channel fails with ErrBroadcastContent before the message
// is fetched (issue #851). A single media item is not a channel feed, so no
// sponsored messages are fetched.
func PrepareMediaRef(ctx context.Context, c *telegram.Client, peerSpec string, messageID int, cache *PeerCache, userID int64, bc BroadcastContent) (*MediaInfo, *MediaFileLocation, error) {
	input, err := resolveMessageReadPeer(ctx, c, peerSpec, cache, userID)
	if err != nil {
		return nil, nil, err
	}
	return prepareMediaRefWith(ctx, c.API(), peerSpec, input, messageID, bc)
}

func resolveMessageReadPeer(ctx context.Context, c *telegram.Client, peerSpec string, cache *PeerCache, userID int64) (tg.InputPeerClass, error) {
	api := c.API()
	inputPeer, err := ResolvePeerCached(ctx, c, peerSpec, cache, userID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	// A bare "channel:<id>"/"user:<id>" spec resolves to a zero AccessHash
	// when the shared PeerCache is absent (Local Bridge daemon passes nil) or
	// cold — Telegram rejects such peers with CHANNEL_INVALID/PEER_ID_INVALID.
	// Recover the hash by scanning the dialog list, same source
	// GetMessages/seedPeerCache use.
	if peerNeedsAccessHash(inputPeer) {
		fromDialogs, derr := findPeerInDialogs(ctx, api, peerSpec)
		if derr != nil {
			return nil, fmt.Errorf("peer %q carries no access hash and was not found in the dialog list; "+
				"call list_dialogs and use an id exactly as returned there: %w", peerSpec, derr)
		}
		inputPeer = fromDialogs
	}
	return inputPeer, refuseHidden(ctx, inputPeer)
}

// prepareMediaRefWith is PrepareMediaRef after peer resolution.
func prepareMediaRefWith(ctx context.Context, api *tg.Client, peerSpec string, inputPeer tg.InputPeerClass, messageID int, bc BroadcastContent) (*MediaInfo, *MediaFileLocation, error) {
	if !bc {
		if err := refuseBroadcastPeer(ctx, api, peerSpec, inputPeer); err != nil {
			return nil, nil, err
		}
	}
	msg, err := readMessageWith(ctx, api, peerSpec, inputPeer, messageID)
	if err != nil {
		return nil, nil, err
	}
	// Content protection: the chat owner marked this content non-savable
	// (Telegram clients disable saving/forwarding). Refuse to mint a
	// download ref rather than silently bypassing the restriction. Checked
	// via ExtractMediaLocation, ahead of the "no downloadable media" check
	// below, to preserve the exact original error-precedence order.
	loc, err := ExtractMediaLocation(msg)
	if err != nil {
		return nil, nil, err
	}
	info := DecodeMediaInfo(msg.Media)
	if info == nil {
		return nil, nil, fmt.Errorf("message %d has no downloadable media", messageID)
	}
	if loc == nil {
		return nil, nil, fmt.Errorf("message %d has media type %q, which is not downloadable", messageID, info.MediaType)
	}
	return info, loc, nil
}

// ExtractMediaLocation extracts the file location from an already-fetched
// tg.Message without making an additional Telegram API call. It mirrors the
// location-extraction logic PrepareMediaRef used to run inline before this
// helper was factored out; PrepareMediaRef now calls this function instead of
// duplicating the switch, so both call sites share one behavior.
//
// Returns (nil, nil) when the message carries no media, or media of a type
// that has no file to download (web_page, contact, location, poll,
// unsupported) — this is not an error, callers that want to skip such
// messages silently can treat a nil location as "nothing to fetch".
//
// Returns a non-nil error when the message is protected content (Noforwards
// set): the chat owner disabled saving/forwarding, so no location is minted
// even though the media itself may otherwise be downloadable.
func ExtractMediaLocation(msg *tg.Message) (*MediaFileLocation, error) {
	if msg == nil {
		return nil, nil
	}
	if msg.Noforwards {
		return nil, fmt.Errorf("message %d is protected content (owner disabled saving/forwarding)", msg.ID)
	}
	loc := &MediaFileLocation{}
	switch m := msg.Media.(type) {
	case *tg.MessageMediaDocument:
		if doc, ok := m.Document.(*tg.Document); ok {
			loc.IsDocument = true
			loc.DocID = doc.ID
			loc.AccessHash = doc.AccessHash
			loc.FileReference = doc.FileReference
		}
	case *tg.MessageMediaPhoto:
		if photo, ok := m.Photo.(*tg.Photo); ok {
			loc.PhotoID = photo.ID
			loc.AccessHash = photo.AccessHash
			loc.FileReference = photo.FileReference
			loc.ThumbSize = largestPhotoSizeType(photo.Sizes)
		}
	}
	if !loc.IsDocument && loc.PhotoID == 0 {
		return nil, nil
	}
	return loc, nil
}

func readMessageWith(ctx context.Context, api *tg.Client, peerSpec string, inputPeer tg.InputPeerClass, messageID int) (*tg.Message, error) {
	var result tg.MessagesMessagesClass
	var err error
	if ch, ok := inputPeer.(*tg.InputPeerChannel); ok {
		result, err = api.ChannelsGetMessages(ctx, &tg.ChannelsGetMessagesRequest{
			Channel: &tg.InputChannel{ChannelID: ch.ChannelID, AccessHash: ch.AccessHash},
			ID:      []tg.InputMessageClass{&tg.InputMessageID{ID: messageID}},
		})
		if err != nil {
			return nil, fmt.Errorf("ChannelsGetMessages: %w", err)
		}
	} else {
		result, err = api.MessagesGetMessages(ctx, []tg.InputMessageClass{&tg.InputMessageID{ID: messageID}})
		if err != nil {
			return nil, fmt.Errorf("MessagesGetMessages: %w", err)
		}
	}
	var rawMsgs []tg.MessageClass
	switch v := result.(type) {
	case *tg.MessagesMessages:
		rawMsgs = v.Messages
	case *tg.MessagesMessagesSlice:
		rawMsgs = v.Messages
	case *tg.MessagesChannelMessages:
		rawMsgs = v.Messages
	}
	var msg *tg.Message
	for _, mc := range rawMsgs {
		if m, ok := mc.(*tg.Message); ok && m.ID == messageID {
			msg = m
			break
		}
	}
	if msg == nil {
		return nil, newCallerFault(ErrMessageNotFound, "message %d not found", messageID)
	}
	// messages.getMessages looks up by GLOBAL message ID with no peer scoping
	// (unlike channels.getMessages) — without this check the confirmation
	// record could label media from a completely different chat with the
	// requested peer.
	if !messageBelongsToPeer(msg, inputPeer) {
		return nil, newCallerFault(ErrMessageNotInPeer, "message %d does not belong to peer %q", messageID, peerSpec)
	}
	return msg, nil
}

// messageBelongsToPeer reports whether msg's owning dialog matches the
// InputPeer the caller asked about. Channel messages arrive pre-scoped via
// channels.getMessages, so a channel input always passes; user/chat inputs
// are compared against the message's PeerID.
func messageBelongsToPeer(msg *tg.Message, input tg.InputPeerClass) bool {
	switch in := input.(type) {
	case *tg.InputPeerChannel:
		return true
	case *tg.InputPeerUser:
		p, ok := msg.PeerID.(*tg.PeerUser)
		return ok && p.UserID == in.UserID
	case *tg.InputPeerChat:
		p, ok := msg.PeerID.(*tg.PeerChat)
		return ok && p.ChatID == in.ChatID
	default:
		return false
	}
}

// peerNeedsAccessHash reports whether the resolved InputPeer is missing the
// access hash Telegram requires for messages.*/channels.* calls. Basic
// groups (InputPeerChat) never carry one.
func peerNeedsAccessHash(p tg.InputPeerClass) bool {
	switch v := p.(type) {
	case *tg.InputPeerChannel:
		return v.AccessHash == 0
	case *tg.InputPeerUser:
		return v.AccessHash == 0
	default:
		return false
	}
}

// findPeerInDialogs locates peerSpec in the dialog list and returns a
// hash-bearing InputPeer for it — the same recovery GetMessages performs via
// its dialog scan, for callers that run without a seeded PeerCache (the
// Local Bridge daemon).
func findPeerInDialogs(ctx context.Context, api *tg.Client, peerSpec string) (tg.InputPeerClass, error) {
	dlgRes, err := api.MessagesGetDialogs(ctx, &tg.MessagesGetDialogsRequest{
		Limit:      200,
		OffsetPeer: &tg.InputPeerEmpty{},
	})
	if err != nil {
		return nil, fmt.Errorf("MessagesGetDialogs: %w", err)
	}
	users, chats, dialogs := decodeDialogsResult(dlgRes)
	for _, dc := range dialogs {
		d, ok := dc.(*tg.Dialog)
		if !ok {
			continue
		}
		hint := dialogFromPeer(d, users, chats)
		if hint == nil {
			continue
		}
		if hint.ID != peerSpec && !matchUsername(hint.Username, peerSpec) {
			continue
		}
		if isHidden(ctx, hint.ID) {
			return nil, ErrPeerHidden
		}
		if input := inputPeerFromPeer(d.Peer, users, chats); input != nil {
			return input, nil
		}
	}
	return nil, newCallerFault(ErrPeerNotInDialogs, "peer %q not in the dialog list", peerSpec)
}

// largestPhotoSizeType returns the type code of the largest downloadable
// photo size by pixel area. Both plain and progressive-JPEG size entries are
// candidates — modern servers often return ONLY photoSizeProgressive for the
// full-resolution rendition, so ignoring it would download a low-res
// thumbnail or nothing at all.
func largestPhotoSizeType(sizes []tg.PhotoSizeClass) string {
	best := ""
	bestArea := 0
	for _, sz := range sizes {
		var typ string
		var area int
		switch ps := sz.(type) {
		case *tg.PhotoSize:
			typ, area = ps.Type, ps.W*ps.H
		case *tg.PhotoSizeProgressive:
			typ, area = ps.Type, ps.W*ps.H
		default:
			continue
		}
		if area > bestArea {
			bestArea = area
			best = typ
		}
	}
	return best
}

// downloaderPartSize mirrors gotd's defaultPartSize
// (telegram/downloader/downloader.go, currently 512 KiB) — the size of each
// block NewDownloader() fetches per RPC round-trip. We don't call
// WithPartSize, so this is what our Downloader actually uses.
const downloaderPartSize = 512 * 1024

// downloaderReadAheadBlocks upper-bounds how many blocks gotd's downloader
// may have already pulled fully over the wire but not yet handed to our
// io.Writer by the time cappedBuffer rejects a FULL-SIZED block. gotd
// v0.144.0's stream() pipeline (telegram/downloader/stream.go) runs the
// network-fetch loop and the write loop concurrently over `toWrite :=
// make(chan block, 1)` — a channel with exactly one slot of buffering. At
// the moment Write is called with the current (about to be rejected) block,
// the fetch loop can already have ANOTHER block sitting in that channel
// slot (sent once the write loop dequeued the previous one) AND have fully
// fetched a THIRD block that it's now blocked trying to send into the
// still-full channel — two blocks fetched-but-undelivered, not just one.
// Both are silently discarded when Stream() returns the cap-exceeded error,
// invisible to cappedBuffer. This is a best-effort upper bound on a
// third-party library's internal buffering/scheduling, not a guaranteed
// exact count — revisit if gotd's part size or channel depth changes.
//
// This margin does NOT apply when the rejected block is short
// (len(p) < downloaderPartSize): gotd's reader.block.last()
// (telegram/downloader/reader.go) uses that exact same condition to decide
// a block is the file's final one, and stream()'s fetch loop stops fetching
// immediately after sending a last block rather than continuing to the next
// one (telegram/downloader/stream.go — `if b.last() { stop(...); return nil
// }`, right after the channel send). A short rejected block therefore means
// the fetch loop had already finished producing for this file by the time
// Write saw it — there is no further block in flight to account for, and
// charging the margin anyway would inflate the aggregate budget with bytes
// that were never transferred, wrongly starving later legitimate items.
const downloaderReadAheadBlocks = 2

// cappedBuffer accumulates downloaded bytes, failing the stream as soon as
// the cap is exceeded so oversized files abort mid-download instead of
// filling memory. consumed tracks the real bytes DownloadMedia's caller
// should charge against an aggregate transfer budget — every Write call's
// len(p) (the block itself was already fully fetched over the wire before
// Write is even called), plus downloaderReadAheadBlocks*downloaderPartSize
// on a rejecting call whose block is full-sized (see
// downloaderReadAheadBlocks' doc for why a short/final rejected block gets
// no such margin). rejected records whether THIS cappedBuffer ever triggered
// that rejection, so DownloadMedia can tell "Stream() failed because of our
// own cap check (margin already charged in Write)" apart from "Stream()
// failed for some other reason (fetch/RPC/context — margin not yet
// charged)" — see DownloadMedia's doc. wrote records whether Write was ever
// called at all: gotd's write loop only calls Write once a block has
// actually been fetched over the wire and handed across the toWrite
// channel, so wrote==false means that channel was still empty when Stream()
// failed — e.g. the very first RPC fetching block one failed before
// producing anything — and there is no possibly-stranded block to charge a
// read-ahead margin for.
type cappedBuffer struct {
	buf      []byte
	cap      int64
	consumed int64
	rejected bool
	wrote    bool
}

func (w *cappedBuffer) Write(p []byte) (int, error) {
	w.wrote = true
	if w.cap > 0 && int64(len(w.buf))+int64(len(p)) > w.cap {
		w.rejected = true
		w.consumed += int64(len(p))
		if len(p) >= downloaderPartSize {
			// A full-sized block means this was NOT the file's final chunk
			// (see downloaderReadAheadBlocks' doc) — gotd's fetch loop would
			// have kept going, so charge the read-ahead margin.
			w.consumed += int64(downloaderReadAheadBlocks * downloaderPartSize)
		}
		return 0, fmt.Errorf("download exceeded %d-byte cap mid-stream", w.cap)
	}
	w.buf = append(w.buf, p...)
	w.consumed += int64(len(p))
	return len(p), nil
}

// mediaPreallocSize returns the capacity DownloadMediaSized should preallocate
// its accumulation buffer to, given the declared file size (sizeHint, 0 when
// unknown — e.g. photos, which MTProto never reports a size for) and the
// effective byte cap (maxBytes, 0 = uncapped). It returns min(sizeHint,
// maxBytes) only when BOTH are positive; otherwise it returns 0 (no
// preallocation, matching pre-#705 behavior) — in particular, an unknown
// size (sizeHint == 0) must never fall back to preallocating maxBytes, which
// would reserve the full cap (today up to 20 MiB) for every small photo.
func mediaPreallocSize(maxBytes, sizeHint int64) int64 {
	if sizeHint <= 0 || maxBytes <= 0 {
		return 0
	}
	if sizeHint < maxBytes {
		return sizeHint
	}
	return maxBytes
}

// newCappedBufferSized builds a cappedBuffer for a maxBytes-capped download,
// preallocating its backing slice per mediaPreallocSize's rule so
// cappedBuffer.Write does not grow a large accumulation via repeated append
// doubling. The cap field (the hard limit enforced in Write) is always
// maxBytes regardless of any preallocation — a sizeHint larger than maxBytes
// only affects how much is preallocated up front, never how much is allowed
// through.
func newCappedBufferSized(maxBytes, sizeHint int64) *cappedBuffer {
	return &cappedBuffer{cap: maxBytes, buf: make([]byte, 0, mediaPreallocSize(maxBytes, sizeHint))}
}

// DownloadMedia fetches the file identified by loc, enforcing maxBytes
// (0 = uncapped). It is a thin wrapper over DownloadMediaSized with no
// declared-size hint (sizeHint=0, i.e. no preallocation) — kept with this
// exact signature so cmd/local/daemon.go and this package's own tests compile
// unchanged.
func DownloadMedia(ctx context.Context, c *telegram.Client, loc MediaFileLocation, maxBytes int64) ([]byte, int64, error) {
	return DownloadMediaSized(ctx, c, loc, maxBytes, 0)
}

// DownloadMediaSized is DownloadMedia plus sizeHint: the file's declared size
// (telegram.MediaInfo.Size / MediaDownloadRef.Size), when known, so the
// accumulation buffer can be preallocated to min(sizeHint, maxBytes) instead
// of growing by append doubling (issue #705). sizeHint == 0 (unknown size,
// e.g. photos) means no preallocation, exactly like DownloadMedia's prior
// behavior — never falling back to preallocating maxBytes itself, which
// would reserve the full cap for every small photo.
//
// It uses gotd's downloader rather than a manual upload.getFile loop: the
// library stops cleanly on the final short chunk (a manual loop keeps
// requesting past EOF and trips OFFSET_INVALID on files whose size is not
// 4KB-aligned) and follows upload.fileCdnRedirect for CDN-served popular
// media, which a bare *tg.UploadFile type assertion would reject.
//
// On error the returned slice is whatever cappedBuffer had accumulated
// before the failure (possibly empty, e.g. an immediate RPC error before any
// chunk arrived) rather than always nil. consumed is the real total bytes
// transferred over the wire for this call — which on a cap-exceeded error
// can exceed len(data), see cappedBuffer's doc — and is what callers that
// bound an aggregate transfer budget across multiple downloads
// (fetchMediaInline) should charge, not len(data).
//
// A Stream() error NOT caused by our own cap rejection (w.rejected == false
// — e.g. a network/RPC failure fetching the next block, or the context
// being canceled) can still leave a block stranded in gotd's internal
// buffer-1 channel: the fetch loop's error return cancels the shared group,
// and the write loop's `case <-ctx.Done(): return ctx.Err()` can win the
// select over `case part := <-toWrite`, abandoning an already-fully-fetched
// block that was sitting in the channel without ever calling our Write.
// cappedBuffer has no visibility into that case at all (Write is simply
// never called with it), so DownloadMediaSized itself charges one
// downloaderReadAheadBlocks*downloaderPartSize margin here instead — but
// only when w.rejected is false (a genuine cap rejection already charged
// its own margin inside Write; charging twice would double-count) AND
// w.wrote is true. w.wrote guards the case where the very first RPC fails
// before delivering any block at all: gotd's toWrite channel is then
// necessarily still empty, so there is nothing that could have been
// stranded, and charging the margin would overcharge a call that
// transferred zero bytes.
func DownloadMediaSized(ctx context.Context, c *telegram.Client, loc MediaFileLocation, maxBytes, sizeHint int64) ([]byte, int64, error) {
	w := newCappedBufferSized(maxBytes, sizeHint)
	d := downloader.NewDownloader().WithAllowCDN(true)
	if _, err := d.Download(c.API(), loc.inputLocation()).Stream(ctx, w); err != nil {
		if !w.rejected && w.wrote {
			w.consumed += int64(downloaderReadAheadBlocks * downloaderPartSize)
		}
		return w.buf, w.consumed, fmt.Errorf("download: %w", err)
	}
	return w.buf, w.consumed, nil
}
