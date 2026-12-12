package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth/qrlogin"
	"github.com/gotd/td/tgerr"
	"rsc.io/qr"
)

// signInWithQR проверяет, можно ли использовать ранее сохранённую сессию.
// Для новой авторизации она показывает QR-код и ждёт сигнал loggedIn, который
// приходит от Telegram после сканирования. Если Telegram запрашивает пароль
// двухэтапной проверки, функция читает его и завершает вход.
func signInWithQR(ctx context.Context, client *telegram.Client, loggedIn qrlogin.LoggedIn) error {
	status, err := client.Auth().Status(ctx)
	if err != nil || status.Authorized {
		return err
	}
	// Auth вызывает эту функцию каждый раз, когда нужно показать новый QR-код.
	_, err = client.QR().Auth(ctx, loggedIn, func(_ context.Context, token qrlogin.Token) error {
		fmt.Fprintln(os.Stderr, "В Telegram откройте Настройки → Устройства → Подключить устройство и отсканируйте QR-код.")
		return writeLoginQR(os.Stderr, token)
	})
	if !tgerr.Is(err, "SESSION_PASSWORD_NEEDED") {
		return err
	}
	password, err := terminalAuth{}.Password(ctx)
	if err != nil {
		return err
	}
	_, err = client.Auth().Password(ctx, password)
	return err
}

// writeLoginQR кодирует одноразовую ссылку входа в матрицу QR-кода.
// Она превращает матрицу в текст для терминала и отправляет его в out.
// Белое поле вокруг рисунка помогает камере распознать края QR-кода.
func writeLoginQR(out io.Writer, token qrlogin.Token) error {
	code, err := qr.Encode(token.URL(), qr.M)
	if err != nil {
		return err
	}

	// Один символ изображает две соседние клетки по вертикали. Например,
	// символ ▀ закрашивает верхнюю клетку, а ▄ — нижнюю.
	const margin = 4
	var display strings.Builder
	// Управляющие последовательности задают цвета для каждой строки QR-кода
	// и сбрасывают их перед переходом на следующую строку.
	for y := -margin; y < code.Size+margin; y += 2 {
		display.WriteString("\x1b[30;107m")
		for x := -margin; x < code.Size+margin; x++ {
			switch top, bottom := code.Black(x, y), code.Black(x, y+1); {
			case top && bottom:
				display.WriteRune('█')
			case top:
				display.WriteRune('▀')
			case bottom:
				display.WriteRune('▄')
			default:
				display.WriteByte(' ')
			}
		}
		display.WriteString("\x1b[0m\n")
	}
	_, err = io.WriteString(out, display.String())
	return err
}
