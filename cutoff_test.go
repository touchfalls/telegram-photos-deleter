package main

import (
	"strings"
	"testing"
	"time"
)

func TestPromptCutoff(t *testing.T) {
	for _, tt := range []struct {
		name  string
		input string
		utc   string
		retry bool
	}{
		{name: "date and time", input: "28.02.2026 23:12\n", utc: "2026-02-28T19:12:00Z"},
		{name: "date at midnight", input: "28.02.2026\n", utc: "2026-02-27T20:00:00Z"},
		{name: "retry after invalid input", input: "29.02.2026\n28.02.2026 25:00\n28.02.2026 23:12\n", utc: "2026-02-28T19:12:00Z", retry: true},
		{name: "end of input"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var output strings.Builder
			got, err := promptCutoff(strings.NewReader(tt.input), &output)
			if tt.utc == "" {
				if err == nil {
					t.Fatal("expected an error when input ends")
				}
				return
			}
			if err != nil || got.UTC().Format(time.RFC3339) != tt.utc || got.Location().String() != "Europe/Samara" {
				t.Fatalf("got %v, %v, want %s in Samara", got, err, tt.utc)
			}
			if strings.Contains(output.String(), "Повторите ввод") != tt.retry {
				t.Errorf("unexpected prompt output %q", output.String())
			}
		})
	}
}
