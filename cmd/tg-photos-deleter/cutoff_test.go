package main

import (
	"strings"
	"testing"
	"time"
)

// TestPromptCutoff передаёт в функцию строки, как если бы их набирали
// в терминале. Он проверяет выбор пояса, полночь для даты без времени,
// повторный запрос после ошибки и завершение ввода. Время сравнивается
// в UTC, чтобы проверить правильность перевода из выбранного пояса.
func TestPromptCutoff(t *testing.T) {
	for _, tt := range []struct {
		name  string
		input string
		utc   string
		retry bool
		zone  string
	}{
		{name: "date and time", input: "\n28.02.2026 23:12\n", utc: "2026-02-28T19:12:00Z", zone: "Europe/Samara"},
		{name: "date at midnight", input: "Europe/Moscow\n28.02.2026\n", utc: "2026-02-27T21:00:00Z", zone: "Europe/Moscow"},
		{name: "retry after invalid input", input: "Wrong/Zone\nUTC\n29.02.2026\n28.02.2026 25:00\n28.02.2026 23:12\n", utc: "2026-02-28T23:12:00Z", retry: true, zone: "UTC"},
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
			if err != nil || got.UTC().Format(time.RFC3339) != tt.utc || got.Location().String() != tt.zone {
				t.Fatalf("got %v, %v, want %s in %s", got, err, tt.utc, tt.zone)
			}
			if strings.Contains(output.String(), "Повторите ввод") != tt.retry {
				t.Errorf("unexpected prompt output %q", output.String())
			}
		})
	}
}
