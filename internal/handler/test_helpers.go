package handler

import (
	"io"
	"log/slog"
)

// testLogger returns a logger for testing that discards output.
func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
