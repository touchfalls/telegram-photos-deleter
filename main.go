package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/telegram/auth/qrlogin"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	"golang.org/x/term"
)

func main() {
	apply := flag.Bool("delete", false, "удалить найденные аватарки")
	useQR := flag.Bool("qr", false, "войти через QR-код")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "Неожиданные аргументы. Для справки используйте -h.")
		os.Exit(2)
	}

	if err := run(*apply, *useQR); err != nil {
		fmt.Fprintln(os.Stderr, "Ошибка:", err)
		os.Exit(1)
	}
}

func run(apply, useQR bool) error {
	values, err := readEnv(".env")
	if err != nil {
		return err
	}
	appID, err := strconv.Atoi(values["TG_API_ID"])
	if err != nil || appID <= 0 {
		return errors.New("TG_API_ID в .env должен быть положительным целым числом")
	}
	appHash := values["TG_API_HASH"]
	if appHash == "" {
		return errors.New("задайте TG_API_HASH в .env")
	}
	phone := values["TG_PHONE"]
	digits, hasPlus := strings.CutPrefix(phone, "+")
	if !hasPlus || digits == "" || strings.IndexFunc(digits, func(r rune) bool {
		return r < '0' || r > '9'
	}) >= 0 {
		return errors.New("задайте TG_PHONE в .env в международном формате с плюсом и цифрами")
	}

	cutoff, err := promptCutoff(os.Stdin, os.Stderr)
	if err != nil {
		return err
	}

	configDir, err := os.UserConfigDir()
	if err != nil {
		return fmt.Errorf("найти каталог для сессии: %w", err)
	}
	sessionDir := filepath.Join(configDir, "tg-photos-deleter")
	if err := os.MkdirAll(sessionDir, 0700); err != nil {
		return fmt.Errorf("создать каталог для сессии: %w", err)
	}
	// shortcut: the session file is shared by all runs, use per-account atomic storage if concurrent runs or account switching are needed.
	options := telegram.Options{
		SessionStorage: &session.FileStorage{Path: filepath.Join(sessionDir, "session.json")},
	}
	var loggedIn qrlogin.LoggedIn
	if useQR {
		dispatcher := tg.NewUpdateDispatcher()
		loggedIn = qrlogin.OnLoginToken(&dispatcher)
		options.UpdateHandler = dispatcher
	}
	client := telegram.NewClient(appID, appHash, options)
	code := auth.CodeAuthenticatorFunc(func(_ context.Context, sent *tg.AuthSentCode) (string, error) {
		prompt := "Новый код входа для этого запуска: "
		if _, ok := sent.Type.(*tg.AuthSentCodeTypeApp); ok {
			prompt = "Новый код для этого запуска из служебного чата Telegram: "
		}
		value, err := readSecret(prompt)
		return strings.TrimSpace(value), err
	})
	// shortcut: gotd's phone flow submits phone_code only, use QR until email_verification is supported.
	flow := auth.NewFlow(terminalAuth{auth.Constant(phone, "", code)}, auth.SendCodeOptions{})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return client.Run(ctx, func(ctx context.Context) error {
		if useQR {
			if err := signInWithQR(ctx, client, loggedIn); err != nil {
				return fmt.Errorf("войти в Telegram через QR: %w", err)
			}
		} else if err := client.Auth().IfNecessary(ctx, flow); err != nil {
			if tgerr.Is(err, "PHONE_CODE_INVALID", "PHONE_CODE_EXPIRED") {
				return fmt.Errorf("запустите go run . заново и введите свежий код для скрипта. Код для my.telegram.org действует только на сайте: %w", err)
			}
			return fmt.Errorf("войти в Telegram: %w", err)
		}
		self, err := client.Self(ctx)
		if err != nil {
			return fmt.Errorf("получить свой аккаунт: %w", err)
		}
		if self.Bot || strings.TrimPrefix(self.Phone, "+") != digits {
			return errors.New("аккаунт сохранённой сессии не совпадает с TG_PHONE")
		}
		name := self.FirstName
		if self.Username != "" {
			name = "@" + self.Username
		}
		fmt.Printf("Аккаунт %s (ID %d)\n", name, self.ID)
		return cleanPhotos(ctx, client.API(), os.Stdout, cutoff, apply)
	})
}

type terminalAuth struct {
	auth.UserAuthenticator
}

func (terminalAuth) Password(context.Context) (string, error) {
	return readSecret("Пароль двухэтапной проверки: ")
}

func readSecret(prompt string) (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", errors.New("для первого входа запустите программу в терминале")
	}
	fmt.Fprint(os.Stderr, prompt)
	data, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	return string(data), err
}
