package main

import (
	"context"
	"strings"
	"testing"
)

func TestDriverCommandsMarkStandaloneRuntime(t *testing.T) {
	t.Run("logged command", func(t *testing.T) {
		var log safeBuffer
		if err := runDriverCommand(context.Background(), &log, "sh", "-c", "test \"$CUPS_DRIVER_RUNTIME\" = 1"); err != nil {
			t.Fatalf("runDriverCommand: %v; log: %s", err, log.String())
		}
	})

	t.Run("captured output command", func(t *testing.T) {
		var log safeBuffer
		out, err := runDriverCommandOutput(context.Background(), &log, "sh", "-c", "printf %s \"$CUPS_DRIVER_RUNTIME\"")
		if err != nil {
			t.Fatalf("runDriverCommandOutput: %v; log: %s", err, log.String())
		}
		if strings.TrimSpace(out) != "1" {
			t.Fatalf("CUPS_DRIVER_RUNTIME = %q, want 1", out)
		}
	})
}
