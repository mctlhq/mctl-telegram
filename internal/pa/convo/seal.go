package convo

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/mctlhq/mctl-telegram/internal/crypto"
)

// KeyInfo is the HKDF info label of the per-principal fragment key (PR #1329
// decision for slice b). Changing it makes every stored fragment unreadable,
// which is acceptable only because conversation state lives at most one TTL.
const KeyInfo = "mctl-pa-conversation/v1"

// The first byte of a sealed fragment says which additional data it was
// sealed with. New rows are always sealVersion. sealVersionV1 rows predate
// the binding of after_seq (#1664); they are still opened, and are gone one
// conversation TTL after the upgrade.
const (
	sealVersionV1 byte = 0x01
	sealVersion   byte = 0x02
)

// The AAD label prefixes the additional data so a fragment blob cannot be
// confused with any other AES-GCM blob sealed under a related key. It differs
// per version, so rewriting the version byte of a stored blob does not make
// it open.
const (
	aadLabelV1 = "mctl-pa-fragment/v1"
	aadLabel   = "mctl-pa-fragment/v2"
)

// ErrSealerKey is returned by NewSealer for anything but a 32-byte key.
var ErrSealerKey = errors.New("pa convo: sealer needs a 32-byte master key")

// Sealer encrypts fragment text with a key derived per principal from the
// service master key (HKDF-SHA256, salt = principal, info = KeyInfo). The
// additional data binds the principal, conversation, sequence number, kind,
// provenance mark and after_seq: a blob moved to another row, a mark flipped
// from external to user, or a fragment moved in history order by editing
// after_seq in the database, fails to open. (A v1 row does not bind
// after_seq; see sealVersionV1.)
type Sealer struct{ master []byte }

// NewSealer builds a Sealer. There is no plaintext fallback: without a key,
// conversation state cannot be stored at all.
func NewSealer(master []byte) (*Sealer, error) {
	if len(master) != 32 {
		return nil, ErrSealerKey
	}
	return &Sealer{master: append([]byte(nil), master...)}, nil
}

func (s *Sealer) aead(principal int64) (cipher.AEAD, error) {
	if principal <= 0 {
		return nil, fmt.Errorf("%w: no principal", ErrInvalid)
	}
	key, err := crypto.DeriveSubkey(s.master, principal, KeyInfo)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func fragmentAAD(version byte, principal int64, conversationID string, seq, afterSeq int64, kind Kind, prov Provenance) []byte {
	label := aadLabel
	if version == sealVersionV1 {
		label = aadLabelV1
	}
	b := make([]byte, 0, len(label)+len(conversationID)+len(kind)+len(prov)+48)
	b = append(b, label...)
	b = binary.BigEndian.AppendUint64(b, uint64(principal))
	b = binary.BigEndian.AppendUint64(b, uint64(seq))
	if version != sealVersionV1 {
		b = binary.BigEndian.AppendUint64(b, uint64(afterSeq))
	}
	for _, part := range []string{conversationID, string(kind), string(prov)} {
		b = binary.BigEndian.AppendUint32(b, uint32(len(part)))
		b = append(b, part...)
	}
	return b
}

// MaxFragmentBytes bounds the text of one sealed fragment. Telegram caps a
// message at 4096 UTF-16 code units (at most 12 KiB of UTF-8) and a caption
// at 1024, so no genuine update comes near it; the bound keeps the sealed
// buffer's size computation from overflowing on an absurd input.
const MaxFragmentBytes = 64 << 10

// Seal returns the stored form of f at (principal, conversationID, seq),
// for a fragment stored on arrival (AfterSeq 0).
func (s *Sealer) Seal(principal int64, conversationID string, seq int64, f Fragment) (SealedFragment, error) {
	return s.SealAfter(principal, conversationID, seq, 0, f)
}

// SealAfter is Seal for a fragment a run appends: afterSeq is the stored
// SealedFragment.AfterSeq, and is bound into the blob.
func (s *Sealer) SealAfter(principal int64, conversationID string, seq, afterSeq int64, f Fragment) (SealedFragment, error) {
	if conversationID == "" || seq <= 0 || afterSeq < 0 || !f.kind.Valid() || !f.prov.Known() {
		return SealedFragment{}, fmt.Errorf("%w: fragment", ErrInvalid)
	}
	if len(f.text) > MaxFragmentBytes {
		return SealedFragment{}, fmt.Errorf("%w: fragment of %d bytes", ErrInvalid, len(f.text))
	}
	gcm, err := s.aead(principal)
	if err != nil {
		return SealedFragment{}, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return SealedFragment{}, err
	}
	out := make([]byte, 0, 1+len(nonce)+len(f.text)+gcm.Overhead())
	out = append(out, sealVersion)
	out = append(out, nonce...)
	out = gcm.Seal(out, nonce, []byte(f.text), fragmentAAD(sealVersion, principal, conversationID, seq, afterSeq, f.kind, f.prov))
	return SealedFragment{
		ConversationID: conversationID,
		Seq:            seq,
		Principal:      principal,
		Kind:           f.kind,
		Provenance:     f.prov,
		Sealed:         out,
		AfterSeq:       afterSeq,
	}, nil
}

// Open decodes a stored fragment for principal. The text comes back only
// inside a Fragment, together with the mark the row carried. A row without
// a known mark is ErrUnmarked and is never decoded; a row that does not open
// under the principal's key and its own (conversation, seq, after_seq, kind,
// mark) is ErrUnreadable.
func (s *Sealer) Open(principal int64, sf SealedFragment) (Fragment, error) {
	if !sf.Provenance.Known() {
		return Fragment{}, ErrUnmarked
	}
	if sf.Principal != principal || !sf.Kind.Valid() {
		return Fragment{}, fmt.Errorf("%w: fragment row", ErrUnreadable)
	}
	gcm, err := s.aead(principal)
	if err != nil {
		return Fragment{}, err
	}
	ns := gcm.NonceSize()
	if len(sf.Sealed) < 1+ns || (sf.Sealed[0] != sealVersion && sf.Sealed[0] != sealVersionV1) {
		return Fragment{}, fmt.Errorf("%w: fragment blob", ErrUnreadable)
	}
	nonce, body := sf.Sealed[1:1+ns], sf.Sealed[1+ns:]
	pt, err := gcm.Open(nil, nonce, body, fragmentAAD(sf.Sealed[0], principal, sf.ConversationID, sf.Seq, sf.AfterSeq, sf.Kind, sf.Provenance))
	if err != nil {
		return Fragment{}, fmt.Errorf("%w: fragment does not open", ErrUnreadable)
	}
	return Fragment{kind: sf.Kind, prov: sf.Provenance, text: string(pt)}, nil
}
