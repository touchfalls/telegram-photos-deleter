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

func signInWithQR(ctx context.Context, client *telegram.Client, loggedIn qrlogin.LoggedIn) error {
	status, err := client.Auth().Status(ctx)
	if err != nil || status.Authorized {
		return err
	}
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

func writeLoginQR(out io.Writer, token qrlogin.Token) error {
	code, err := qr.Encode(token.URL(), qr.M)
	if err != nil {
		return err
	}

	// Each character displays two vertically adjacent modules.
	const margin = 4
	var display strings.Builder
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
