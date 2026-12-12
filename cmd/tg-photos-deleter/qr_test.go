package main

import (
	"strings"
	"testing"

	"github.com/gotd/td/telegram/auth/qrlogin"
	"rsc.io/qr"
)

// TestWriteLoginQR создаёт вымышленный токен и сравнивает терминальный рисунок
// с ожидаемой матрицей QR-кода. Тест проверяет размер белого поля и положение
// каждой закрашенной клетки.
func TestWriteLoginQR(t *testing.T) {
	token := qrlogin.NewToken([]byte("test login token"), 0)
	code, err := qr.Encode(token.URL(), qr.M)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := writeLoginQR(&out, token); err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(rows) != (code.Size+9)/2 {
		t.Fatalf("got %d terminal rows for %d QR modules", len(rows), code.Size)
	}
	for row, line := range rows {
		line = strings.TrimSuffix(strings.TrimPrefix(line, "\x1b[30;107m"), "\x1b[0m")
		modules := []rune(line)
		if len(modules) != code.Size+8 {
			t.Fatalf("got %d columns in row %d", len(modules), row)
		}
		for col, symbol := range modules {
			top := symbol == '█' || symbol == '▀'
			bottom := symbol == '█' || symbol == '▄'
			x, y := col-4, row*2-4
			if top != code.Black(x, y) || bottom != code.Black(x, y+1) {
				t.Fatalf("incorrect QR modules in row %d column %d", row, col)
			}
		}
	}
}
