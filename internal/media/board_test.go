package media

import (
	"context"
	"os"
	"path/filepath"
	"testing"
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
		"title only": {Title: `Черен петък: -50% на 'всичко' \ "нови" {цени}`},
	}
	for name, b := range cases {
		t.Run(name, func(t *testing.T) {
			if err := b.Normalize(); err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			out := filepath.Join(dir, "out.png")
			job := b.Job("", out)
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
