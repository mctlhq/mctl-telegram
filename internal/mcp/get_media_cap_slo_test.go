package mcp

import (
	"context"
	"errors"
	"fmt"
	"testing"

	mcpserver "github.com/mark3labs/mcp-go/server"
	"github.com/mctlhq/mctl-telegram/internal/auth"
	"github.com/mctlhq/mctl-telegram/internal/metrics"
	"github.com/mctlhq/mctl-telegram/internal/telegram"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

// A file over the download cap is refused by design, so it must not burn the
// tool-availability SLI, whether the size was declared or the overflow was
// found mid-stream. A real download failure still burns it. The audit row
// records an error in every case.
func TestGetMedia_DownloadCapIsCallerError(t *testing.T) {
	cases := []struct {
		name       string
		size       int64
		downloadTo error
		want       string
	}{
		{"declared size over the cap", 1001, nil, statusCallerError},
		{"overflow found mid-stream", 0, fmt.Errorf("download: %w", telegram.ErrDownloadCapExceeded), statusCallerError},
		{"real download failure", 0, errors.New("download: connection reset by peer"), "error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.downloadTo != nil {
				real := getMediaDownloader
				getMediaDownloader = func(*Server, context.Context, int64, *MediaDownloadRef) ([]byte, error) {
					return nil, tc.downloadTo
				}
				t.Cleanup(func() { getMediaDownloader = real })
			}
			checkGetMediaStatus(t, tc.size, tc.want)
		})
	}
}

func checkGetMediaStatus(t *testing.T, size int64, wantStatus string) {
	t.Helper()
	s, uid := newGetMediaGateTestServer(t)
	reg := metrics.New()
	s.Metrics = reg

	const peer = "user:12345"
	const messageID = 42
	conf, err := s.Confirms.Issue(uid, "media", HashMediaPayload(peer, int64(messageID)))
	if err != nil {
		t.Fatalf("Confirms.Issue: %v", err)
	}
	s.MediaStore.Set(conf.ID, &MediaDownloadRef{
		Peer:      peer,
		MessageID: messageID,
		MediaType: "document",
		Size:      size,
		Location:  telegram.MediaFileLocation{IsDocument: true, DocID: 1, AccessHash: 1},
	})

	tool, handler := s.toolGetMedia()
	srv := mcpserver.NewMCPServer("cap-test", "0",
		mcpserver.WithToolCapabilities(true),
		mcpserver.WithToolHandlerMiddleware(s.recordToolCall),
	)
	srv.AddTool(tool, handler)
	id := &auth.Identity{UserID: uid, TelegramID: getMediaGateTestTGID, Scopes: []string{"telegram:messages:read"}}
	callTool(t, auth.With(context.Background(), id), srv, "get_media", map[string]any{
		"peer":            peer,
		"message_id":      float64(messageID),
		"confirmation_id": conf.ID,
	})

	for _, status := range []string{"ok", "error", statusCallerError} {
		want := 0.0
		if status == wantStatus {
			want = 1
		}
		if got := testutil.ToFloat64(reg.ToolInvocationsTotal.WithLabelValues("get_media", status, "user")); got != want {
			t.Errorf("ToolInvocationsTotal{get_media,%s} = %v, want %v", status, got, want)
		}
	}
	if r := latestAuditReason(t, s.Store, uid); wantStatus == statusCallerError && r != ReasonInvalidArgument {
		t.Errorf("reason = %q, want %q", r, ReasonInvalidArgument)
	}
	if _, status, _ := latestAudit(t, s.Store, uid); status != "error" {
		t.Errorf("audit status = %q, want error", status)
	}
}
