package logging

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRedirectedLogging(t *testing.T) {
	for _, format := range []Format{FormatText, FormatJSON} {
		t.Run(format.String(), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "hound.log")
			file, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}

			logger := slog.New(format.handlerFor(file, slog.LevelWarn))
			logger.Info("filtered out")
			logger.Warn("test message", "repo", "hound")
			if err := file.Close(); err != nil {
				t.Fatal(err)
			}

			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			line := string(data)
			if strings.Contains(line, "\x1b") || strings.Count(line, "\n") != 1 {
				t.Fatalf("expected one uncolored log line, got %q", line)
			}

			switch format {
			case FormatText:
				if !strings.HasSuffix(line, " level=WARN msg=\"test message\" repo=hound\n") {
					t.Fatalf("unexpected text output: %q", line)
				}
			case FormatJSON:
				var record map[string]string
				if err := json.Unmarshal(data, &record); err != nil {
					t.Fatal(err)
				}
				if record["level"] != "WARN" || record["msg"] != "test message" || record["repo"] != "hound" {
					t.Fatalf("unexpected JSON output: %q", line)
				}
			}
		})
	}
}
