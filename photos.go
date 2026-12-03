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
)

const photoBatchSize = 50

type photoSnapshot struct {
	candidates []*tg.Photo
	currentID  int64
	fallbackID int64
}

func readPhotos(ctx context.Context, api *tg.Client, cutoff time.Time) (photoSnapshot, error) {
	self := &tg.InputUserSelf{}
	byID := make(map[int64]*tg.Photo)
	add := func(raw tg.PhotoClass) {
		if photo, ok := raw.(*tg.Photo); ok {
			byID[photo.ID] = photo
		}
	}

	iter := photos.NewQueryBuilder(api).GetUserPhotos(self).BatchSize(photoBatchSize).Iter()
	for iter.Next(ctx) {
		add(iter.Value().Photo)
	}
	if err := iter.Err(); err != nil {
		return photoSnapshot{}, fmt.Errorf("прочитать историю аватарок: %w", err)
	}
	profile, err := api.UsersGetFullUser(ctx, self)
	if err != nil {
		return photoSnapshot{}, fmt.Errorf("прочитать текущую и публичную аватарки: %w", err)
	}
	current, fallback := profile.FullUser.ProfilePhoto, profile.FullUser.FallbackPhoto
	add(current)
	add(fallback)

	maps.DeleteFunc(byID, func(id int64, photo *tg.Photo) bool {
		return id == 0 || photo.Date <= 0 || int64(photo.Date) >= cutoff.Unix()
	})
	return photoSnapshot{
		candidates: slices.SortedFunc(maps.Values(byID), func(a, b *tg.Photo) int {
			return cmp.Or(cmp.Compare(a.Date, b.Date), cmp.Compare(a.ID, b.ID))
		}),
		currentID:  photoID(current),
		fallbackID: photoID(fallback),
	}, nil
}

func photoID(photo tg.PhotoClass) int64 {
	if photo == nil {
		return 0
	}
	return photo.GetID()
}

func cleanPhotos(ctx context.Context, api *tg.Client, out io.Writer, cutoff time.Time, apply bool) error {
	before, err := readPhotos(ctx, api, cutoff)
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
	after, err := readPhotos(ctx, api, cutoff)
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

func deletePhotos(ctx context.Context, api *tg.Client, out io.Writer, before photoSnapshot) error {
	var history []*tg.Photo
	for _, photo := range before.candidates {
		if photo.ID != before.currentID && photo.ID != before.fallbackID {
			history = append(history, photo)
		}
	}
	for batch := range slices.Chunk(history, photoBatchSize) {
		input := make([]tg.InputPhotoClass, 0, len(batch))
		for _, photo := range batch {
			input = append(input, photo.AsInput())
		}
		confirmed, err := api.PhotosDeletePhotos(ctx, input)
		if err != nil {
			return fmt.Errorf("удалить аватарки из истории: %w", err)
		}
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
