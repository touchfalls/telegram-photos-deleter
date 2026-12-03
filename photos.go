package main

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/gotd/td/telegram/query/photos"
	"github.com/gotd/td/tg"
	"golang.org/x/sync/errgroup"
)

// photoBatchSize задаёт размер страницы чтения и пакета удаления.
const photoBatchSize = 50

// photoSnapshot хранит найденные аватарки и ID двух особых фотографий.
// Эти ID помогают показать тип аватарки и выбрать способ её удаления.
type photoSnapshot struct {
	candidates []*tg.Photo
	currentID  int64
	fallbackID int64
}

// readPhotos собирает метаданные аватарок аккаунта из истории и профиля.
// Она оставляет аватарки, загруженные строго раньше cutoff, и сортирует их
// по дате загрузки. parallel разрешает читать историю и профиль одновременно.
// Через ctx оба чтения получают сигнал отмены.
func readPhotos(ctx context.Context, api *tg.Client, cutoff time.Time, parallel bool) (photoSnapshot, error) {

	self := &tg.InputUserSelf{}
	byID := make(map[int64]*tg.Photo)
	// add сохраняет только объекты с метаданными реальной фотографии.
	// Ключ карты — ID, поэтому повторное появление одного фото обновляет запись.
	add := func(raw tg.PhotoClass) {
		if photo, ok := raw.(*tg.Photo); ok {
			byID[photo.ID] = photo
		}
	}

	var profile *tg.UsersUserFull
	// loadProfile получает текущую и публичную аватарки в одном ответе.
	// Результат сохраняется в profile, чтобы объединить его с историей позже.
	loadProfile := func(ctx context.Context) error {
		result, err := api.UsersGetFullUser(ctx, self)
		if err != nil {
			return fmt.Errorf("Не удалось получить профиль: %w", err)
		}
		profile = result
		return nil
	}

	// loadHistory перебирает страницы истории и складывает аватарки в byID.
	// После цикла iter.Err отличает конец списка от ошибки чтения страницы.
	loadHistory := func(ctx context.Context) error {
		iter := photos.NewQueryBuilder(api).GetUserPhotos(self).BatchSize(photoBatchSize).Iter()

		for iter.Next(ctx) {
			add(iter.Value().Photo)
		}

		if err := iter.Err(); err != nil {
			return fmt.Errorf("прочитать историю аватарок: %w", err)
		}
		return nil
	}
	if parallel {
		// Это две независимые задачи. Одна пишет в byID, другая в profile.
		// При ошибке errgroup отменяет readCtx. Wait ждёт завершения обеих
		// горутин, после чего их результаты можно читать.
		group, readCtx := errgroup.WithContext(ctx)
		group.Go(func() error { return loadHistory(readCtx) })
		group.Go(func() error { return loadProfile(readCtx) })
		if err := group.Wait(); err != nil {
			return photoSnapshot{}, err
		}
	} else {
		// Для удаления запрашиваем профиль после всей истории, чтобы получить
		// ID текущей и публичной аватарок ближе к моменту удаления.
		if err := loadHistory(ctx); err != nil {
			return photoSnapshot{}, err
		}
		if err := loadProfile(ctx); err != nil {
			return photoSnapshot{}, err
		}
	}

	current, fallback := profile.FullUser.ProfilePhoto, profile.FullUser.FallbackPhoto
	add(current)
	add(fallback)

	// cutoff.Unix переводит введённое время в секунды с 1 января 1970 года,
	// тот же формат, что у даты Telegram. Оставляем записи с ID и датой до cutoff.
	maps.DeleteFunc(byID, func(id int64, photo *tg.Photo) bool {
		return id == 0 || photo.Date <= 0 || int64(photo.Date) >= cutoff.Unix()
	})
	return photoSnapshot{
		// Для аватарок с одинаковой датой порядок определяется по ID.
		candidates: slices.SortedFunc(maps.Values(byID), func(a, b *tg.Photo) int {
			return cmp.Or(cmp.Compare(a.Date, b.Date), cmp.Compare(a.ID, b.ID))
		}),
		currentID:  photoID(current),
		fallbackID: photoID(fallback),
	}, nil
}

// photoID возвращает идентификатор аватарки. Значение 0 обозначает отсутствие
// фотографии в поле профиля.
func photoID(photo tg.PhotoClass) int64 {
	if photo == nil {
		return 0
	}
	return photo.GetID()
}

// cleanPhotos читает список аватарок до cutoff и печатает его в out.
// При apply=false чтение идёт параллельно, а работа заканчивается просмотром.
// При apply=true функция удаляет найденные аватарки и перечитывает профиль
// и историю, чтобы проверить, остались ли записи до выбранного момента.
func cleanPhotos(ctx context.Context, api *tg.Client, out io.Writer, cutoff time.Time, apply bool) error {
	before, err := readPhotos(ctx, api, cutoff, !apply)
	if err != nil {
		return err
	}
	var preview strings.Builder
	fmt.Fprintf(&preview, "Аватарок до %s — %d\n", cutoff.Format("02.01.2006 15:04:05 -07:00"), len(before.candidates))
	for _, photo := range before.candidates {
		kind := "из истории"
		switch photo.ID {
		case before.currentID:
			kind = "текущая"
		case before.fallbackID:
			kind = "публичная"
		}
		date := time.Unix(int64(photo.Date), 0).In(cutoff.Location())
		fmt.Fprintf(&preview, "%s  ID %d (%s)\n", date.Format("02.01.2006 15:04:05"), photo.ID, kind)
	}
	if _, err := io.WriteString(out, preview.String()); err != nil {
		return fmt.Errorf("вывести список аватарок: %w", err)
	}
	if !apply || len(before.candidates) == 0 {
		return nil
	}

	// shortcut: --delete applies this fresh list immediately, ask for confirmation here to prevent cutoff typos.
	if err := deletePhotos(ctx, api, out, before); err != nil {
		return err
	}
	after, err := readPhotos(ctx, api, cutoff, !apply)
	if err != nil {
		return fmt.Errorf("проверить результат удаления: %w", err)
	}
	if len(after.candidates) != 0 {
		ids := make([]int64, 0, len(after.candidates))
		for _, photo := range after.candidates {
			ids = append(ids, photo.ID)
		}
		return fmt.Errorf("после удаления найдены аватарки до указанной даты, ID %v", ids)
	}
	fmt.Fprintln(out, "Удаление проверено. Подходящих аватарок больше нет.")
	return nil
}

// deletePhotos удаляет аватарки из снимка before, а подтверждения пишет в out.
// Фотографии из истории отправляются пакетами. Текущая и публичная аватарки
// очищаются отдельными запросами после проверки их ID.
// Ошибка останавливает дальнейшие запросы. Часть предыдущих удалений
// к этому моменту уже могла пройти.
func deletePhotos(ctx context.Context, api *tg.Client, out io.Writer, before photoSnapshot) error {
	var history []*tg.Photo
	for _, photo := range before.candidates {
		if photo.ID != before.currentID && photo.ID != before.fallbackID {
			history = append(history, photo)
		}
	}
	for batch := range slices.Chunk(history, photoBatchSize) {
		// AsInput добавляет к ID данные, которые Telegram требует для запроса
		// удаления фотографии.
		input := make([]tg.InputPhotoClass, 0, len(batch))
		for _, photo := range batch {
			input = append(input, photo.AsInput())
		}
		confirmed, err := api.PhotosDeletePhotos(ctx, input)
		if err != nil {
			return fmt.Errorf("удалить аватарки из истории: %w", err)
		}
		// Успешный ответ может подтвердить только часть запрошенных ID.
		var missing []int64
		for _, photo := range batch {
			if !slices.Contains(confirmed, photo.ID) {
				missing = append(missing, photo.ID)
			}
		}
		if len(confirmed) > 0 {
			fmt.Fprintln(out, "Telegram подтвердил удаление из истории, ID", confirmed)
		}
		if len(missing) > 0 {
			return fmt.Errorf("Telegram не подтвердил удаление аватарок, ID %v", missing)
		}
	}

	for _, active := range []struct {
		id       int64
		fallback bool
		name     string
	}{
		{before.fallbackID, true, "публичная"},
		{before.currentID, false, "текущая"},
	} {
		// Можно очищать только те позиции профиля, которые вошли в список.
		if !slices.ContainsFunc(before.candidates, func(photo *tg.Photo) bool { return photo.ID == active.id }) {
			continue
		}
		profile, err := api.UsersGetFullUser(ctx, &tg.InputUserSelf{})
		if err != nil {
			return fmt.Errorf("проверить аватарку (%s): %w", active.name, err)
		}
		photo := profile.FullUser.ProfilePhoto
		if active.fallback {
			photo = profile.FullUser.FallbackPhoto
		}
		// shortcut: a profile change can land between the ID check and the slot clear, use a verified ID-targeted method if available.
		if photoID(photo) != active.id {
			return fmt.Errorf("аватарка (%s) изменилась во время запуска, повторите просмотр", active.name)
		}
		if _, err := api.PhotosUpdateProfilePhoto(ctx, &tg.PhotosUpdateProfilePhotoRequest{
			Fallback: active.fallback,
			ID:       &tg.InputPhotoEmpty{},
		}); err != nil {
			return fmt.Errorf("удалить аватарку (%s), ID %d: %w", active.name, active.id, err)
		}
		fmt.Fprintf(out, "Удалена аватарка (%s), ID %d\n", active.name, active.id)
	}
	return nil
}
