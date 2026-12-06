package convo

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"testing"
)

// #1664: after_seq decides history order, so a row whose after_seq was edited
// in the database does not open, and rewriting the version byte to the older
// format that did not bind it does not help.
// Mutation: leave after_seq out of fragmentAAD.
func TestSealer_BindsAfterSeq(t *testing.T) {
	s, err := NewSealer(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	for _, after := range []int64{0, 4} {
		sf, err := s.SealAfter(aliceID, "conv-a", 7, after, NewFragment(KindAssistant, ProvenanceExternal, "answer"))
		if err != nil {
			t.Fatal(err)
		}
		if sf.AfterSeq != after {
			t.Fatalf("AfterSeq = %d, want %d", sf.AfterSeq, after)
		}
		if f, err := s.Open(aliceID, sf); err != nil || f.text != "answer" {
			t.Fatalf("after %d: control open: %v", after, err)
		}
		moved := sf
		moved.AfterSeq = after + 1
		if _, err := s.Open(aliceID, moved); !errors.Is(err, ErrUnreadable) {
			t.Fatalf("after %d edited: open = %v, want ErrUnreadable", after, err)
		}
		moved.Sealed = append([]byte{sealVersionV1}, sf.Sealed[1:]...)
		if _, err := s.Open(aliceID, moved); !errors.Is(err, ErrUnreadable) {
			t.Fatalf("after %d downgraded: open = %v, want ErrUnreadable", after, err)
		}
	}
	if _, err := s.SealAfter(aliceID, "conv-a", 7, -1, NewFragment(KindText, ProvenanceUser, "x")); !errors.Is(err, ErrInvalid) {
		t.Fatalf("negative after_seq: %v, want ErrInvalid", err)
	}
}

// Rows written before the upgrade stay readable, whatever their after_seq.
func TestSealer_OpensV1Rows(t *testing.T) {
	s, err := NewSealer(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := s.aead(aliceID)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		t.Fatal(err)
	}
	// The v1 layout, spelled out so a change to fragmentAAD cannot move it.
	aad := []byte("mctl-pa-fragment/v1")
	aad = binary.BigEndian.AppendUint64(aad, uint64(aliceID))
	aad = append(aad, 0, 0, 0, 0, 0, 0, 0, 7)
	for _, part := range []string{"conv-a", string(KindAssistant), string(ProvenanceExternal)} {
		aad = append(aad, 0, 0, 0, byte(len(part)))
		aad = append(aad, part...)
	}
	blob := gcm.Seal(append([]byte{sealVersionV1}, nonce...), nonce, []byte("old answer"), aad)
	f, err := s.Open(aliceID, SealedFragment{ConversationID: "conv-a", Seq: 7, Principal: aliceID,
		Kind: KindAssistant, Provenance: ProvenanceExternal, Sealed: blob, AfterSeq: 4})
	if err != nil || f.text != "old answer" {
		t.Fatalf("v1 row: %q %v", f.text, err)
	}
}
