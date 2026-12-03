package main

import (
	"log/slog"
	"testing"
)

func TestApplyLogLevel(t *testing.T) {
	cases := []struct {
		name    string
		value   string
		start   slog.Level
		want    slog.Level
		wantErr bool
	}{
		{"debug", "debug", slog.LevelInfo, slog.LevelDebug, false},
		{"upper case", "DEBUG", slog.LevelInfo, slog.LevelDebug, false},
		{"padded", "  warn ", slog.LevelInfo, slog.LevelWarn, false},
		{"error", "error", slog.LevelInfo, slog.LevelError, false},
		{"info stays info", "info", slog.LevelInfo, slog.LevelInfo, false},
		{"empty keeps the level", "", slog.LevelWarn, slog.LevelWarn, false},
		{"typo keeps the level", "verbose", slog.LevelInfo, slog.LevelInfo, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lv := new(slog.LevelVar)
			lv.Set(tc.start)
			err := applyLogLevel(lv, tc.value)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if got := lv.Level(); got != tc.want {
				t.Fatalf("level = %v, want %v", got, tc.want)
			}
		})
	}
}

// The package-level variable is what main hands to the handler: a fresh one
// must be Info, the level the server has always started at.
func TestLogLevelStartsAtInfo(t *testing.T) {
	if got := logLevel.Level(); got != slog.LevelInfo {
		t.Fatalf("default level = %v, want info", got)
	}
}
