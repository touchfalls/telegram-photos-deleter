package main

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
)

// testInvoker позволяет подставить в Telegram-клиент обычную функцию.
// Тест сам записывает ответ для каждого запроса или возвращает ошибку.
type testInvoker func(bin.Encoder, bin.Decoder) error

// Invoke реализует метод, который ожидает Telegram-клиент. Он передаёт
// запрос input и место для ответа output в функцию из теста.
func (f testInvoker) Invoke(_ context.Context, input bin.Encoder, output bin.Decoder) error {
	return f(input, output)
}

// TestPreviewRequestsOverlap проверяет параллельность в обычном просмотре.
// Каждый мнимый запрос сообщает о своём старте и ждёт запуска второго.
// При последовательном чтении первый запрос ждёт до истечения таймаута,
// и cleanPhotos возвращает эту ошибку тесту.
func TestPreviewRequestsOverlap(t *testing.T) {
	historyStarted := make(chan struct{})
	profileStarted := make(chan struct{})
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	// waitStarted ждёт, пока второй запрос закроет свой канал. select также
	// слушает сигнал таймаута, чтобы ожидание всегда могло закончиться.
	waitStarted := func(started <-chan struct{}) error {
		select {
		case <-started:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	// Каждый обработчик сначала закрывает свой канал, затем ждёт чужой.
	// Закрытый канал остаётся доступен для чтения, даже если его закрыли
	// до того, как второй запрос начал ждать.
	api := tg.NewClient(testInvoker(func(input bin.Encoder, output bin.Decoder) error {
		switch input.(type) {
		case *tg.PhotosGetUserPhotosRequest:
			close(historyStarted)
			if err := waitStarted(profileStarted); err != nil {
				return err
			}
			output.(*tg.PhotosPhotosBox).Photos = &tg.PhotosPhotos{}
			return nil

		case *tg.UsersGetFullUserRequest:
			close(profileStarted)
			if err := waitStarted(historyStarted); err != nil {
				return err
			}
			output.(*tg.UsersUserFull).FullUser = tg.UserFull{}
			return nil

		default:
			return errors.New("неожиданный запрос")
		}
	}))

	// false выбирает просмотр. Поскольку история в этом тесте пуста,
	// дата произвольна, а вывод можно передать в io.Discard.
	if err := cleanPhotos(ctx, api, io.Discard, time.Unix(200, 0), false); err != nil {
		t.Fatal(err)
	}
}

// TestCleanPhotos запускает просмотр и удаление с подставными ответами Telegram.
// Каждый набор данных проверяет отдельный сценарий, включая пустой список,
// фильтрацию по дате, чтение нескольких страниц и неполное удаление.
// Тест сверяет ошибки, ID в запросах на удаление и текст просмотра.
func TestCleanPhotos(t *testing.T) {
	cutoff := time.Date(2026, time.February, 28, 19, 12, 0, 0, time.UTC)
	// photo создаёт тестовую аватарку на заданное число секунд раньше
	// или позже cutoff. Смещение 0 задаёт саму границу.
	photo := func(id int64, extraSeconds int) *tg.Photo {
		return &tg.Photo{ID: id, Date: int(cutoff.Unix()) + extraSeconds, AccessHash: 123}
	}

	for _, tt := range []struct {
		name        string
		apply       bool
		empty       bool
		partial     bool
		changing    bool
		unverified  bool
		readError   bool
		wantErr     string
		wantHistory []int64
		wantSlots   []bool
	}{
		{name: "preview"},
		{name: "no matches", apply: true, empty: true},
		{name: "delete", apply: true, wantHistory: []int64{12, 11}, wantSlots: []bool{true, false}},
		{name: "partial deletion", apply: true, partial: true, wantErr: "ID [11]", wantHistory: []int64{12, 11}},
		{name: "changed fallback", apply: true, changing: true, wantErr: "изменилась", wantHistory: []int64{12, 11}},
		{
			name: "unverified deletion", apply: true, unverified: true, wantErr: "ID [14]",
			wantHistory: []int64{12, 11}, wantSlots: []bool{true, false},
		},
		{name: "page read error", apply: true, readError: true, wantErr: "follow-up page failed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// Короткая страница и пустая запись идут перед старыми аватарками.
			// Это проверяет, что клиент продолжит чтение истории.
			history := []tg.PhotoClass{photo(21, 0), photo(22, 1), &tg.PhotoEmpty{ID: 31}}
			var profile tg.UserFull
			if !tt.empty {
				profile.SetProfilePhoto(photo(13, -2))
				profile.SetFallbackPhoto(photo(14, -4))
				history = append(history, photo(11, -1), photo(13, -2), photo(12, -3), photo(11, -1))
			}
			var offsets []int
			var historyIDs []int64
			var slots []bool
			var fullReads int
			// Заглушка хранит историю и профиль в памяти и обновляет их при
			// удалении. Поэтому повторное чтение видит результат операции.
			client := tg.NewClient(testInvoker(func(input bin.Encoder, output bin.Decoder) error {
				switch req := input.(type) {
				case *tg.PhotosGetUserPhotosRequest:
					if _, ok := req.UserID.(*tg.InputUserSelf); !ok {
						t.Fatalf("history requested for %T", req.UserID)
					}
					offsets = append(offsets, req.Offset)
					if tt.readError && req.Offset > 0 {
						return errors.New("follow-up page failed")
					}
					output.(*tg.PhotosPhotosBox).Photos = &tg.PhotosPhotosSlice{
						Count:  len(history),
						Photos: history[req.Offset:min(req.Offset+2, len(history))],
					}
				case *tg.UsersGetFullUserRequest:
					if _, ok := req.ID.(*tg.InputUserSelf); !ok {
						t.Fatalf("full profile requested for %T", req.ID)
					}
					fullReads++
					if tt.changing && fullReads == 2 {
						profile.SetFallbackPhoto(photo(23, 1))
					}
					output.(*tg.UsersUserFull).FullUser = profile
				case *tg.PhotosDeletePhotosRequest:
					var confirmed []int64
					for _, entry := range req.ID {
						p := entry.(*tg.InputPhoto)
						if p.AccessHash != 123 {
							t.Fatalf("photo %d lost its access hash", p.ID)
						}
						historyIDs = append(historyIDs, p.ID)
						if !tt.partial || p.ID != 11 {
							confirmed = append(confirmed, p.ID)
						}
					}
					output.(*tg.LongVector).Elems = confirmed
					history = slices.DeleteFunc(history, func(p tg.PhotoClass) bool {
						return slices.Contains(confirmed, p.GetID())
					})
				case *tg.PhotosUpdateProfilePhotoRequest:
					if _, ok := req.ID.(*tg.InputPhotoEmpty); !ok || req.Bot != nil {
						t.Fatalf("unexpected clear request: %v", req)
					}
					slots = append(slots, req.Fallback)
					if req.Fallback {
						if !tt.unverified {
							profile.FallbackPhoto = nil
						}
					} else {
						profile.ProfilePhoto = nil
						history = slices.DeleteFunc(history, func(p tg.PhotoClass) bool { return p.GetID() == 13 })
					}
				default:
					t.Fatalf("unexpected request %T", req)
				}
				return nil
			}))

			var out strings.Builder
			err := cleanPhotos(t.Context(), client, &out, cutoff, tt.apply)
			if tt.wantErr == "" && err != nil || tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("error = %v, want %q", err, tt.wantErr)
			}
			if len(offsets) < 2 || offsets[0] != 0 || offsets[1] != 2 {
				t.Errorf("page offsets = %v, want at least [0 2]", offsets)
			}
			if !slices.Equal(historyIDs, tt.wantHistory) || !slices.Equal(slots, tt.wantSlots) {
				t.Errorf("deleted history %v and slots %v, want %v and %v", historyIDs, slots, tt.wantHistory, tt.wantSlots)
			}
			if tt.name == "preview" {
				if strings.Count(out.String(), "ID 11 (") != 1 || !strings.Contains(out.String(), "ID 14 (публичная)") ||
					strings.Contains(out.String(), "ID 21 (") || strings.Contains(out.String(), "ID 22 (") {
					t.Errorf("unexpected preview:\n%s", &out)
				}
			}
		})
	}
}
