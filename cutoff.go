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

func promptCutoff(in io.Reader, out io.Writer) (time.Time, error) {
	samara, err := time.LoadLocation("Europe/Samara")
	if err != nil {
		return time.Time{}, err
	}

	const dateLayout = "02.01.2006"
	input := bufio.NewScanner(in)
	for {
		if _, err := fmt.Fprint(out, "Дата отсечения по Самаре (ДД.ММ.ГГГГ ЧЧ:ММ или ДД.ММ.ГГГГ для 00:00): "); err != nil {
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
		if cutoff, err := time.ParseInLocation(layout, value, samara); err == nil {
			return cutoff, nil
		}
		if _, err := fmt.Fprintln(out, "Неверная дата или время. Повторите ввод."); err != nil {
			return time.Time{}, err
		}
	}
}
