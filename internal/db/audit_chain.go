package db

import (
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"hash"
	"time"
)

// hashAuditEntry computes the canonical SHA-256 over the fixed-order
// fields of one audit row, chained with prev. The encoding is "field
// length || field bytes" for every variable-length field so two adjacent
// (peer || status) strings cannot collide with a single longer (peer)
// string. Integer fields are big-endian to be platform-independent.
//
// Field order (frozen — changing this invalidates every existing chain):
//  1. prev_hash bytes
//  2. user_id BE64
//  3. tool_name (len-prefixed)
//  4. peer_redacted (len-prefixed)
//  5. status (len-prefixed)
//  6. error (len-prefixed)
//  7. created_at unix-nanos BE64
//  8. call_path (len-prefixed) — appended ONLY when callPath.Valid (M4+ rows).
//     Rows written before the M4 call_path column was added have a NULL
//     call_path and were hashed over fields 1–7 only; omitting the field
//     here for NULL keeps those pre-M4 chains valid after the column lands.
func hashAuditEntry(prev []byte, userID int64, tool, peer, status, errCol string, callPath sql.NullString, createdAt time.Time, edge auditEdge) []byte {
	return hashAuditEntryWithDenyCode(prev, userID, tool, peer, status, errCol, callPath, createdAt, edge, sql.NullString{})
}

// auditDenyCodeMarker opens the deny-code block inside the hash input (#1271).
const auditDenyCodeMarker = 0x02

// hashAuditEntryWithDenyCode is hashAuditEntry plus field 10:
//
//  10. deny_code -- appended ONLY when denyCode.Valid, as marker byte 0x02
//     followed by the len-prefixed code. It follows the correlation block, so
//     a NULL code leaves every earlier row hashing exactly as before. The
//     marker differs from auditEdgeMarker (0x01), so the two optional blocks
//     cannot be confused. A non-NULL empty code is encoded (and differs from
//     NULL); writers never store one.
//
// Compatibility: a verifier built before this field existed recomputes a
// non-NULL-code row without the block and reports it as tampered. Rolling
// back to such a binary after denial rows with a code exist therefore makes
// VerifyAuditChain fail on those rows; there is no discriminator that lets an
// old verifier recognise the unknown block.
func hashAuditEntryWithDenyCode(prev []byte, userID int64, tool, peer, status, errCol string, callPath sql.NullString, createdAt time.Time, edge auditEdge, denyCode sql.NullString) []byte {
	h := sha256.New()
	h.Write(prev)
	writeBE64(h, uint64(userID))
	writeLenPrefixed(h, []byte(tool))
	writeLenPrefixed(h, []byte(peer))
	writeLenPrefixed(h, []byte(status))
	writeLenPrefixed(h, []byte(errCol))
	writeBE64(h, uint64(createdAt.UTC().UnixNano()))
	if callPath.Valid {
		writeLenPrefixed(h, []byte(callPath.String))
	}
	// Correlation block (mctl-telegram#617 Slice 2). Written only when at
	// least one field is set, so every row created before these columns
	// existed hashes exactly as it did then and VerifyAuditChain still
	// confirms it -- the same backward-compatible rule call_path follows
	// above. The leading marker byte keeps the block unambiguous: without it,
	// "call_path set, correlation unset" and "call_path unset, correlation
	// set" could serialize to the same bytes.
	if !edge.empty() {
		h.Write([]byte{auditEdgeMarker})
		writeLenPrefixed(h, []byte(edge.RequestID))
		writeLenPrefixed(h, []byte(edge.Route))
		writeLenPrefixed(h, []byte(edge.MCPMethod))
		writeLenPrefixed(h, []byte(edge.MCPName))
		writeLenPrefixed(h, []byte(edge.ProtocolVersion))
	}
	if denyCode.Valid {
		h.Write([]byte{auditDenyCodeMarker})
		writeLenPrefixed(h, []byte(denyCode.String))
	}
	return h.Sum(nil)
}

// matchesTruncatedTime reports whether want is the hash of a time that a
// Postgres timestamp stores as stored: stored, plus 1 to 999 nanoseconds.
// Rows written before created_at was truncated were hashed over the full
// value, which was not kept. Every other field must still match exactly, so
// what is left open is the part of the time below a microsecond.
func matchesTruncatedTime(stored time.Time, want []byte, hashAt func(time.Time) []byte) bool {
	if stored.Nanosecond()%int(time.Microsecond) != 0 {
		return false
	}
	for ns := time.Duration(1); ns < time.Microsecond; ns++ {
		if bytesEqual(hashAt(stored.Add(ns)), want) {
			return true
		}
	}
	return false
}

// auditEdgeMarker opens the correlation block inside the hash input.
const auditEdgeMarker = 0x01

// auditEdge is the hash-input view of the correlation columns. It mirrors
// edgectx.Context but lives here so internal/db does not depend on the HTTP
// layer's package for a value it only ever hashes and stores.
type auditEdge struct {
	RequestID       string
	Route           string
	MCPMethod       string
	MCPName         string
	ProtocolVersion string
}

func (e auditEdge) empty() bool { return e == auditEdge{} }

func writeBE64(h hash.Hash, v uint64) {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], v)
	h.Write(b[:])
}

func writeLenPrefixed(h hash.Hash, p []byte) {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], uint32(len(p)))
	h.Write(b[:])
	h.Write(p)
}
