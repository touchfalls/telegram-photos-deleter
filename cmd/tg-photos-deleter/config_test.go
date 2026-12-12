package main

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestReadEnv создаёт временный .env с вымышленными параметрами.
// Он проверяет чтение обычных и заключённых в кавычки значений. Отдельный
// пример проверяет сообщение об ошибке на случайную выдачу значения.
func TestReadEnv(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("# test settings\n\nTG_API_ID=123\nTG_API_HASH='example'\nTG_PHONE=\"+79990000000\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := readEnv(path)
	want := map[string]string{"TG_API_ID": "123", "TG_API_HASH": "example", "TG_PHONE": "+79990000000"}
	if err != nil || !maps.Equal(got, want) {
		t.Fatal("could not load test credentials", err)
	}

	const marker = "sensitive-test-value"
	if err := os.WriteFile(path, []byte("TG_API_HASH=\""+marker+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readEnv(path); err == nil || strings.Contains(err.Error(), marker) {
		t.Fatal("invalid configuration must fail without revealing its contents")
	}
}
