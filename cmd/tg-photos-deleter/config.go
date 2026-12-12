package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
)

// readEnv открывает .env по указанному пути и читает его построчно.
// Каждую строку вида ИМЯ=значение функция превращает в запись карты, где ключом
// служит имя. Пустые строки и комментарии пропускаются, парные кавычки
// вокруг значения снимаются. Ошибка синтаксиса показывает путь и номер строки.
func readEnv(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("создайте %s в каталоге проекта по примеру из README.md", path)
	}
	if err != nil {
		return nil, fmt.Errorf("открыть %s: %w", path, err)
	}
	defer file.Close()

	// shortcut: read literal assignments, add a dotenv parser if interpolation is needed.
	values := make(map[string]string)
	scanner := bufio.NewScanner(file)
	for lineNum := 1; scanner.Scan(); lineNum++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			return nil, fmt.Errorf("%s, строка %d: ожидается запись ИМЯ=значение", path, lineNum)
		}
		value = strings.TrimSpace(value)
		if value != "" && (value[0] == '\'' || value[0] == '"') {
			if len(value) == 1 || value[len(value)-1] != value[0] {
				return nil, fmt.Errorf("%s, строка %d: отсутствует закрывающая кавычка", path, lineNum)
			}
			value = value[1 : len(value)-1]
		}
		values[key] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("прочитать %s: %w", path, err)
	}
	return values, nil
}
