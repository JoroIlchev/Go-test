package media

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBoardNormalize(t *testing.T) {
	b := Board{Title: "  Меню  ", Rows: []BoardRow{{Name: " Кафе ", Value: "2,50 лв."}, {}}}
	if err := b.Normalize(); err != nil || b.W != 1920 || b.H != 1080 || b.Title != "Меню" || len(b.Rows) != 1 || b.Background != "#111827" {
		t.Fatalf("defaults: %v %+v", err, b)
	}
	odd := Board{W: 635, H: 1081, Title: "X"}
	if err := odd.Normalize(); err != nil || odd.W != 634 || odd.H != 1080 {
		t.Fatalf("even sides: %v %+v", err, odd)
	}
	for name, bad := range map[string]Board{
		"nothing":   {},
		"too small": {W: 100, H: 100, Title: "X"},
		"colour":    {Title: "X", TextColor: "white"},
		"long row":  {Rows: []BoardRow{{Name: string(make([]rune, 61))}}},
	} {
		if err := bad.Normalize(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestBoardCountdown(t *testing.T) {
	sofia, _ := time.LoadLocation("Europe/Sofia")
	b := Board{Title: "Остават {дни} дни", Rows: []BoardRow{{Name: "{days}", Value: "x"}}, CountTo: "2026-12-24"}
	for at, want := range map[string]int{
		"2026-12-20T23:59:00": 4, "2026-12-24T08:00:00": 0, "2026-12-30T08:00:00": 0, "2026-10-24T12:00:00": 61,
	} {
		now, _ := time.ParseInLocation("2006-01-02T15:04:05", at, sofia)
		if got := b.DaysLeft(now); got != want {
			t.Errorf("%s: %d days, want %d", at, got, want)
		}
	}
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, sofia)
	if r := b.Resolved(now); r.Title != "Остават 3 дни" || r.Rows[0].Name != "3" || b.Title != "Остават {дни} дни" {
		t.Fatalf("resolved: %+v", r)
	}
}

// TestBoardRender draws boards with the real ffmpeg; BOARD_OUT keeps the
// pictures there to look at.
func TestBoardRender(t *testing.T) {
	tools := FindTools(filepath.Join("..", "..", "tools"))
	if tools.FFmpeg == "" {
		t.Skip("ffmpeg not available")
	}
	font, err := FindFont(Fonts["arial"])
	if err != nil {
		t.Skip(err)
	}
	keep := os.Getenv("BOARD_OUT")
	menu := Board{Title: "Обедно меню", Footer: "Всеки ден от 12:00 до 15:00 · доставка 0888 123 456", Rows: []BoardRow{
		{Name: "Супа на деня", Value: "4,50 лв."}, {Name: "Пилешко с ориз", Value: "9,90 лв."},
		{Name: "Салата „Шопска“", Value: "6,80 лв."}, {Name: "Десерт", Value: "3,90 лв."}, {Name: "Кафе", Value: "2,50 лв."}}}
	cases := map[string]Board{
		"menu":       menu,
		"zone":       {W: 634, H: 1080, Title: "Днес в залата", Rows: []BoardRow{{Name: "07:00", Value: "Йога"}, {Name: "12:15", Value: "Пилатес"}, {Name: "18:30", Value: "Кросфит"}, {Name: "20:00", Value: "Зумба"}}, Background: "#1e3a8a", ValueColor: "#facc15"},
		"portrait":   {W: 1080, H: 1920, Title: "Работно време", Rows: []BoardRow{{Name: "Пон – Пет", Value: "07:00 – 22:00"}, {Name: "Събота", Value: "09:00 – 20:00"}, {Name: "Неделя", Value: "почивен ден"}}},
		"menu+qr":    {Title: "Обедно меню", Subtitle: "Поръчай от масата", QR: "https://example.com/menu", Rows: menu.Rows},
		"zone+qr":    {W: 634, H: 1080, Title: "Wi-Fi", Subtitle: "Сканирай и се свържи", QR: "WIFI:T:WPA;S:Gym;P:secret;;", Footer: "Парола: secret"},
		"countdown":  {Title: "До Коледа остават {дни} дни", Subtitle: "Подаръчни карти на рецепцията", CountTo: "2026-12-24"},
		"title only": {Title: `Черен петък: -50% на 'всичко' \ "нови" {цени}`},
	}
	for name, b := range cases {
		t.Run(name, func(t *testing.T) {
			if err := b.Normalize(); err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			out := filepath.Join(dir, "out.png")
			qr := ""
			if b.QR != "" {
				qr = filepath.Join(dir, "qr.png")
				if err := WriteQR(b.QR, qr, b.QRPixels()); err != nil {
					t.Fatal(err)
				}
			}
			job := b.Resolved(time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC)).Job("", qr, out)
			for f, content := range job.Files {
				if err := os.WriteFile(filepath.Join(dir, f), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := copyFile(font, filepath.Join(dir, SlideshowFont)); err != nil {
				t.Fatal(err)
			}
			cmd := command(context.Background(), tools.FFmpeg, job.Args...)
			cmd.Dir = dir
			if err := run(cmd); err != nil {
				t.Fatal(err)
			}
			w, h, err := ImageSize(out)
			if err != nil || w != b.W || h != b.H {
				t.Fatalf("size %dx%d, want %dx%d (%v)", w, h, b.W, b.H, err)
			}
			if keep != "" {
				copyFile(out, filepath.Join(keep, name+".png"))
			}
		})
	}
}
