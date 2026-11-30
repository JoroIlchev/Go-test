package media

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Board is the recipe for a picture made of text: a title, rows of
// "name ... value" (a menu, a price list, opening hours, a class timetable)
// and a footer, in the client's colours and font. The hub renders it to a
// PNG and renders it again in place when it is edited, so every campaign
// showing it gets the new prices without publishing again.
type Board struct {
	W          int        `json:"w"`
	H          int        `json:"h"`
	Title      string     `json:"title"`
	Rows       []BoardRow `json:"rows"`
	Footer     string     `json:"footer,omitempty"`
	Font       string     `json:"font"`               // one of Fonts
	Background string     `json:"background"`         // #rrggbb
	ImageID    int64      `json:"image_id,omitempty"` // a background picture, darkened under the text
	TitleColor string     `json:"title_color"`
	TextColor  string     `json:"text_color"`
	ValueColor string     `json:"value_color"`
}

type BoardRow struct {
	Name  string `json:"name"`
	Value string `json:"value,omitempty"`
}

const (
	minBoardSide    = 160
	maxBoardSide    = 3840
	maxBoardRows    = 30
	maxBoardTitle   = 80
	maxBoardName    = 60
	maxBoardValue   = 30
	maxBoardFooter  = 160
	boardTitleFile  = "title.txt"
	boardFooterFile = "footer.txt"
)

func ParseBoard(raw string) (Board, error) {
	var b Board
	err := json.Unmarshal([]byte(raw), &b)
	return b, err
}

func (b Board) JSON() string {
	out, _ := json.Marshal(b)
	return string(out)
}

// Normalize fills defaults and rejects boards the renderer cannot honour.
func (b *Board) Normalize() error {
	if b.W == 0 && b.H == 0 {
		b.W, b.H = maxLongSide, maxShortSide
	}
	if b.W < minBoardSide || b.H < minBoardSide || b.W > maxBoardSide || b.H > maxBoardSide {
		return fmt.Errorf("the board must be %d to %d pixels on each side", minBoardSide, maxBoardSide)
	}
	b.W, b.H = b.W&^1, b.H&^1
	oneLine := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	b.Title, b.Footer = oneLine(b.Title), oneLine(b.Footer)
	rows := []BoardRow{}
	for _, r := range b.Rows {
		r.Name, r.Value = oneLine(r.Name), oneLine(r.Value)
		if r.Name == "" && r.Value == "" {
			continue
		}
		if utf8.RuneCountInString(r.Name) > maxBoardName || utf8.RuneCountInString(r.Value) > maxBoardValue {
			return fmt.Errorf("a row may have up to %d characters and its value up to %d", maxBoardName, maxBoardValue)
		}
		rows = append(rows, r)
	}
	b.Rows = rows
	if len(b.Rows) > maxBoardRows {
		return fmt.Errorf("at most %d rows", maxBoardRows)
	}
	if b.Title == "" && len(b.Rows) == 0 {
		return errors.New("write a title or at least one row")
	}
	if utf8.RuneCountInString(b.Title) > maxBoardTitle || utf8.RuneCountInString(b.Footer) > maxBoardFooter {
		return fmt.Errorf("the title may have up to %d characters and the footer up to %d", maxBoardTitle, maxBoardFooter)
	}
	if b.Font == "" {
		b.Font = "arial"
	}
	if _, ok := Fonts[b.Font]; !ok {
		return fmt.Errorf("invalid font %q", b.Font)
	}
	for _, c := range []*string{&b.Background, &b.TitleColor, &b.TextColor, &b.ValueColor} {
		*c = strings.ToLower(*c)
	}
	def := func(c *string, v string) {
		if *c == "" {
			*c = v
		}
	}
	def(&b.Background, "#111827")
	def(&b.TitleColor, "#ffffff")
	def(&b.TextColor, "#ffffff")
	def(&b.ValueColor, "#ffcc00")
	for _, c := range []string{b.Background, b.TitleColor, b.TextColor, b.ValueColor} {
		if !hexColor.MatchString(c) {
			return fmt.Errorf("invalid colour %q", c)
		}
	}
	return nil
}

// Job builds the render, like Slideshow.Job: ffmpeg runs in the job
// directory with the texts in Files and the font as SlideshowFont. image is
// the background picture's path, or empty.
func (b Board) Job(image, out string) Job {
	w, h := b.W, b.H
	files := map[string]string{}
	var g strings.Builder
	args := []string{"-v", "error", "-y"}
	if image != "" {
		args = append(args, "-i", image)
		fmt.Fprintf(&g, "[0:v]scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,setsar=1,"+
			"drawbox=x=0:y=0:w=iw:h=ih:color=black@0.6:t=fill", w, h, w, h)
	} else {
		args = append(args, "-f", "lavfi", "-i", fmt.Sprintf("color=c=0x%s:s=%dx%d", hexOf(b.Background), w, h))
		g.WriteString("[0:v]null")
	}

	side := min(w, h)
	margin := side * 6 / 100
	inner := float64(w - 2*margin)
	// Average glyph width of a bold font is a bit over half its size.
	fitWidth := func(runes int) int { return int(inner / (0.58 * float64(max(runes, 1)))) }
	text := func(file, color string, size int, x, y string) {
		fmt.Fprintf(&g, ",drawtext=fontfile=%s:textfile=%s:expansion=none:fontsize=%d:fontcolor=0x%s:x=%s:y=%s",
			SlideshowFont, file, size, hexOf(color), x, y)
	}

	top, bottom := margin, h-margin
	if b.Footer != "" {
		footerFS := max(12, min(h*4/100, fitWidth(utf8.RuneCountInString(b.Footer))))
		files[boardFooterFile] = b.Footer
		bottom -= footerFS
		text(boardFooterFile, b.TextColor, footerFS, "(w-text_w)/2", strconv.Itoa(bottom))
		bottom -= footerFS / 2
	}
	titleFS, titleH := 0, 0
	if b.Title != "" {
		titleFS = min(h*11/100, w*12/100, fitWidth(utf8.RuneCountInString(b.Title)))
		titleH = titleFS
		if len(b.Rows) > 0 {
			titleH = titleFS * 3 / 2
		}
	}
	n := len(b.Rows)
	fs, rowH := 0, 0.0
	if n > 0 {
		longest := 0
		for _, r := range b.Rows {
			longest = max(longest, utf8.RuneCountInString(r.Name)+utf8.RuneCountInString(r.Value)+3)
		}
		rowH = float64(bottom-top-titleH) / float64(n)
		fs = min(int(rowH*0.55), h*7/100, fitWidth(longest))
		if titleFS > 0 {
			fs = min(fs, titleFS*3/4)
		}
		fs = max(fs, 10)
		// Few rows on a tall board stay together rather than spread out.
		rowH = min(rowH, float64(fs)*2.2)
	}
	// The title and the rows sit together in the middle of the free space.
	top += (bottom - top - titleH - int(rowH*float64(n))) / 2
	if b.Title != "" {
		files[boardTitleFile] = b.Title
		text(boardTitleFile, b.TitleColor, titleFS, "(w-text_w)/2", strconv.Itoa(top))
		top += titleH
	}
	line := max(1, fs/20)
	for i, r := range b.Rows {
		rowTop := float64(top) + rowH*float64(i)
		// Both texts sit on one baseline, whatever their letters.
		base := strconv.Itoa(int(rowTop+rowH/2+float64(fs)*0.35)) + "-ascent"
		if r.Name != "" {
			name := fmt.Sprintf("n%d.txt", i)
			files[name] = r.Name
			text(name, b.TextColor, fs, strconv.Itoa(margin), base)
		}
		if r.Value != "" {
			value := fmt.Sprintf("v%d.txt", i)
			files[value] = r.Value
			text(value, b.ValueColor, fs, fmt.Sprintf("w-text_w-%d", margin), base)
		}
		if i > 0 {
			fmt.Fprintf(&g, ",drawbox=x=%d:y=%d:w=%d:h=%d:color=0x%s@0.3:t=fill", margin, int(rowTop), w-2*margin, line, hexOf(b.ValueColor))
		}
	}
	g.WriteString(",format=rgb24[v]")
	files["graph.txt"] = g.String()
	args = append(args, "-/filter_complex", "graph.txt", "-map", "[v]", "-frames:v", "1", out)
	return Job{Args: args, Files: files}
}

func hexOf(c string) string { return strings.TrimPrefix(c, "#") }
