# Telegram Profile Photo Cleaner

[Русский](#русский) · [English](#english)

## Русский

Консольная утилита на Go для удаления аватарок личного профиля Telegram. Она проверяет историю, текущую и отдельную публичную аватарки, включая видеоаватарки. Дату загрузки сообщает Telegram. Скрипт выбирает аватарки, загруженные строго раньше указанного момента.

### Готовые сборки

Скачайте архив `tg-photos-deleter-<версия>.tar.gz` со страницы [GitHub Releases](https://github.com/touchfalls/telegram-photos-deleter/releases) и распакуйте его. Скопируйте `.env.example` в `.env` рядом с бинарником и заполните настройки по инструкции ниже.

- На macOS с Apple Silicon запустите `./tg-photos-deleter` из распакованной папки.
- На Windows x64 запустите `tg-photos-deleter.bat`. Он откроет соседний `tg-photos-deleter.exe` и передаст ему аргументы командной строки, например `--qr` для входа по QR-коду или `--delete` для удаления после предварительного просмотра.

### Настройка и запуск из исходников

Для запуска из исходников нужен Go 1.26 или новее. Возьмите `api_id` и `api_hash` в разделе **API development tools** на [my.telegram.org](https://my.telegram.org/apps).

```sh
cp -n .env.example .env
chmod 600 .env
```

Заполните `TG_API_ID`, `TG_API_HASH` и `TG_PHONE` в файле `.env` в корне проекта. Номер указывайте в международном формате с плюсом. Git игнорирует `.env`. Храните этот файл и файл сессии как пароли.

### Предварительный просмотр и вход

```sh
go run ./cmd/tg-photos-deleter
```

При каждом запуске скрипт сначала спрашивает часовой пояс. Нажмите Enter, чтобы выбрать `Europe/Samara`, или введите другой пояс, например `Europe/Moscow` или `UTC`.

Затем введите дату отсечения в выбранном поясе. Формат `28.02.2026 23:12` задаёт точное время, а `28.02.2026` означает 00:00 этого дня. Аватарки, загруженные в этот момент или позже, сохраняются.

При первом входе используйте свежий код для текущего запуска. Если скрипт укажет на служебный чат Telegram, откройте его в приложении под номером `TG_PHONE`. Код для входа на my.telegram.org действует только на сайте. Код и пароль двухэтапной проверки вводятся скрыто.

Если код не приходит или Telegram требует подтверждение по электронной почте, нажмите `Ctrl+D` при пустом вводе и запустите `go run ./cmd/tg-photos-deleter --qr`. Отсканируйте QR-код в Telegram на телефоне через **Настройки → Устройства → Подключить устройство**.

Обычный запуск показывает аккаунт, количество и ID подходящих аватарок. Авторизованная сессия сохраняется в каталоге конфигурации пользователя. На macOS это `~/Library/Application Support/tg-photos-deleter/session.json`.

### Удаление

После просмотра запустите команду ниже и введите тот же часовой пояс и ту же дату отсечения. Скрипт получит свежий список, выведет его и сразу запустит удаление. После этого он перечитает профиль и историю для проверки.

```sh
go run ./cmd/tg-photos-deleter --delete
```

Удаление необратимо. Дождитесь завершения команды, прежде чем менять аватарки в других клиентах Telegram. Если выполнение прервалось, повторите просмотр, чтобы проверить, что осталось.

### Проверки

```sh
go test ./...
go vet ./...
go build ./...
```

### Сборка и выпуск

`make build` сохраняет бинарник в `binaries/`. Для выпуска запустите `./scripts/release.sh <новая-версия>` с авторизованным `gh` из чистой ветки `main`, совпадающей с `origin/main`. Скрипт запускает `make test` с детектором гонок, собирает обе платформы, упаковывает бинарники, батник, README и `.env.example`, отправляет тег и публикует GitHub Release.

## English

A Go command-line tool for deleting profile photos from your personal Telegram account. It checks the photo history, the current profile photo, and the separate public photo, including profile videos. Telegram supplies the upload timestamp. The tool selects profile photos uploaded strictly before the cutoff.

### Download a binary

Download and extract `tg-photos-deleter-<version>.tar.gz` from [GitHub Releases](https://github.com/touchfalls/telegram-photos-deleter/releases). Copy `.env.example` to `.env` next to the executable and fill in the settings below.

- On macOS with Apple Silicon, run `./tg-photos-deleter` from the extracted folder.
- On Windows x64, run `tg-photos-deleter.bat`. It starts the adjacent `tg-photos-deleter.exe` and passes through command-line arguments such as `--qr` for QR sign-in or `--delete` for deletion after previewing.

### Setup and run from source

Running from source requires Go 1.26 or newer. Get your `api_id` and `api_hash` under **API development tools** at [my.telegram.org](https://my.telegram.org/apps).

```sh
cp -n .env.example .env
chmod 600 .env
```

Fill in `TG_API_ID`, `TG_API_HASH`, and `TG_PHONE` in the `.env` file at the project root. Use your international phone number with a leading plus sign. Git ignores `.env`. Treat this file and the session file like passwords.

### Preview and sign in

```sh
go run ./cmd/tg-photos-deleter
```

On each run, the tool first asks for a time zone. Press Enter to use `Europe/Samara` or enter another zone, such as `Europe/Moscow` or `UTC`.

Then enter the cutoff in the selected time zone. Enter `28.02.2026 23:12` to specify a time or `28.02.2026` to use midnight at the start of that date. Profile photos uploaded at or after the cutoff are kept.

On your first sign-in, use the verification code sent for that run. If prompted to check the Telegram service chat, open it in the app signed in as `TG_PHONE`. The my.telegram.org login code is only for the website. The terminal hides the code and two-step verification password as you type.

If the code does not arrive or Telegram requires email verification, press `Ctrl+D` on an empty input line and run `go run ./cmd/tg-photos-deleter --qr`. On your phone, open **Settings → Devices → Link Desktop Device** in Telegram and scan the QR code.

The default run displays the account, the number of matches, and their IDs. The authorized session is saved in your user configuration directory. On macOS, the file is `~/Library/Application Support/tg-photos-deleter/session.json`.

### Delete

After previewing, run the command below and enter the same time zone and cutoff. The tool fetches and displays a fresh list and immediately starts deletion. It then reads the profile and photo history again to verify the result.

```sh
go run ./cmd/tg-photos-deleter --delete
```

Deletion is permanent. Wait for the command to finish before changing your profile photos in another Telegram client. If the run is interrupted, preview again to see what remains.

### Checks

```sh
go test ./...
go vet ./...
go build ./...
```

### Build and release

`make build` writes the binary to `binaries/`. To publish a release, run `./scripts/release.sh <new-version>` with an authenticated `gh` from a clean `main` branch that matches `origin/main`. The script runs `make test` with the race detector, builds for both platforms, packages the binaries, batch launcher, README, and `.env.example`, pushes the tag, and publishes the GitHub release.
