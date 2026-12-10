package main

import (
	"fmt"
	"log/slog"
	"strings"
)

// logLevel is the process-wide minimum level of the default logger. It starts
// at Info so everything logged before the configuration is read behaves as it
// always did, and applyLogLevel moves it once LOG_LEVEL is known.
var logLevel = new(slog.LevelVar)

// applyLogLevel sets lv from a LOG_LEVEL value: debug, info, warn or error,
// in any case. The variable used to be read into the config and then ignored,
// so setting it changed nothing and debug lines could never be switched on.
// An empty value keeps the current level; an unknown one is an error and also
// keeps it, so a typo cannot silence the logs.
func applyLogLevel(lv *slog.LevelVar, value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(value)); err != nil {
		return fmt.Errorf("unknown LOG_LEVEL %q (want debug, info, warn or error): %w", value, err)
	}
	lv.Set(level)
	return nil
}
