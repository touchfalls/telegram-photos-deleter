package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	_ "time/tzdata"
)

// promptCutoff сначала запрашивает часовой пояс, затем дату отсечения в нём.
// Enter в первом запросе выбирает Europe/Samara. Дата без времени означает
// полночь в выбранном поясе. При неверном вводе повторяется текущий запрос.
// in и out позволяют использовать терминал в программе и строки в тестах.
func promptCutoff(in io.Reader, out io.Writer) (time.Time, error) {
	defaultZone := "Europe/Samara"
	// Один Scanner обслуживает оба вопроса. В его буфере могут уже быть
	// строки, прочитанные из in наперёд.
	input := bufio.NewScanner(in)
	var location *time.Location

	for {
		if _, err := fmt.Fprintln(out, "Часовой пояс [Europe/Samara]: "); err != nil {
			return time.Time{}, err
		}
		if !input.Scan() {
			if err := input.Err(); err != nil {
				return time.Time{}, fmt.Errorf("прочитать часовой пояс: %w", err)
			}
			return time.Time{}, errors.New("ввод даты отсечения завершён")
		}

		zoneName := strings.TrimSpace(input.Text())
		if strings.EqualFold(zoneName, "") {
			zoneName = defaultZone
		}
		if loaded, err := time.LoadLocation(zoneName); err != nil {
			fmt.Fprintln(out, "Неизвестный часовой пояс. Примеры: Europe/Moscow, UTC.")
			continue
		} else {
			location = loaded
			break
		}
	}

	// Go задаёт формат даты образцом. В "02.01.2006" числа обозначают
	// день, месяц и год, а при наличии времени добавляется образец "15:04".
	const dateLayout = "02.01.2006"
	for {
		if _, err := fmt.Fprintf(out, "Дата отсечения по %s (ДД.ММ.ГГГГ ЧЧ:ММ или ДД.ММ.ГГГГ для 00:00): ", location.String()); err != nil {
			return time.Time{}, err
		}
		if !input.Scan() {
			if err := input.Err(); err != nil {
				return time.Time{}, fmt.Errorf("прочитать дату отсечения: %w", err)
			}
			return time.Time{}, errors.New("ввод даты отсечения завершён")
		}

		value := strings.TrimSpace(input.Text())
		layout := dateLayout
		if strings.Contains(value, " ") {
			layout += " 15:04"
		}
		if cutoff, err := time.ParseInLocation(layout, value, location); err == nil {
			return cutoff, nil
		}
		if _, err := fmt.Fprintln(out, "Неверная дата или время. Повторите ввод."); err != nil {
			return time.Time{}, err
		}
	}
}
