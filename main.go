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

// main запускается первой при вызове go run . или собранного файла.
// Она читает флаги, передаёт их в run и печатает ошибки в stderr.
// Код выхода 2 означает ошибку аргументов, а 1 — ошибку во время работы.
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

// run читает настройки Telegram из .env и запрашивает дату отсечения.
// Она подготавливает локальное хранилище сессии, входит в Telegram и сверяет
// номер аккаунта с TG_PHONE. После проверки она передаёт работу в cleanPhotos.
// apply включает удаление, а useQR выбирает QR-вход при необходимости авторизации.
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
	// После начального плюса разрешены только цифры. IndexFunc возвращает
	// позицию первого символа, для которого проверка возвращает true.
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
	sessionPath := filepath.Join(sessionDir, "session.json")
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
	// gotd вызывает эту функцию после отправки одноразового кода. sent.Type
	// подсказывает, пришёл ли он в служебный чат Telegram.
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

	// По Ctrl+C контекст отменяется. Клиент передаёт отмену текущим запросам.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	// client.Run держит соединение с Telegram открытым на время этой функции.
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
		fmt.Fprintf(os.Stderr, "Файл сессии Telegram: %s\n", sessionPath)
		return cleanPhotos(ctx, client.API(), os.Stdout, cutoff, apply)
	})
}

// terminalAuth встраивает auth.UserAuthenticator из gotd. Методы входа
// берутся у встроенного объекта, а Password читает пароль из терминала.
type terminalAuth struct {
	auth.UserAuthenticator
}

// Password читает пароль двухэтапной проверки после запроса от Telegram.
// И обычный вход, и вход по QR используют здесь один скрытый ввод.
func (terminalAuth) Password(context.Context) (string, error) {
	return readSecret("Пароль двухэтапной проверки: ")
}

// readSecret выводит подсказку в stderr и читает введённую строку в терминале.
// term.ReadPassword скрывает символы при наборе. Этой функцией читаются
// одноразовые коды входа и пароли двухэтапной проверки.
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
