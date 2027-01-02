package telegram

import (
	"errors"
	"fmt"
	"testing"
)

func TestCappedBuffer_OverflowIsErrDownloadCapExceeded(t *testing.T) {
	w := newCappedBufferSized(4, 0)
	if _, err := w.Write([]byte("1234")); err != nil {
		t.Fatalf("a file of exactly the cap: %v", err)
	}
	_, err := w.Write([]byte("5"))
	if !errors.Is(fmt.Errorf("download: %w", err), ErrDownloadCapExceeded) {
		t.Fatalf("err = %v, want ErrDownloadCapExceeded", err)
	}
	if got, want := err.Error(), "download exceeded 4-byte cap mid-stream"; got != want {
		t.Fatalf("message = %q, want %q", got, want)
	}
}
