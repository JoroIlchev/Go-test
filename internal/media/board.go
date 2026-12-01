package media

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"marquee/internal/i18n"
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
	Subtitle   string     `json:"subtitle,omitempty"`
	Rows       []BoardRow `json:"rows"`
	Footer     string     `json:"footer,omitempty"`
	Font       string     `json:"font"`               // one of Fonts
	Background string     `json:"background"`         // #rrggbb
	ImageID    int64      `json:"image_id,omitempty"` // a background picture, darkened under the text
	TitleColor string     `json:"title_color"`
	TextColor  string     `json:"text_color"`
	ValueColor string     `json:"value_color"`
	QR         string     `json:"qr,omitempty"` // what a QR code on the board opens
	// CountTo is a date (2006-01-02); {дни} or {days} in the texts becomes
	// the days left until it, and the hub draws the board again every night.
	CountTo string `json:"count_to,omitempty"`
	// Sheet is a table link the rows come from (see FetchSheet); Rows then
	// hold the last rows read, so the board stays as it was while the table
	// cannot be opened, and SheetError says why.
	Sheet       string `json:"sheet,omitempty"`
	SheetHeader bool   `json:"sheet_header,omitempty"` // the table's first row holds column names
	SheetError  string `json:"sheet_error,omitempty"`
	// Weather makes the board a forecast: the subtitle and the rows are
	// written from it (see Forecast.Apply); WeatherError says why the last
	// read failed while the board keeps the last forecast.
	Weather      *BoardWeather `json:"weather,omitempty"`
	WeatherError string        `json:"weather_error,omitempty"`
}

type BoardRow struct {
	Name  string `json:"name"`
	Value string `json:"value,omitempty"`
}

const (
	minBoardSide      = 160
	maxBoardSide      = 3840
	maxBoardRows      = 30
	maxBoardTitle     = 80
	maxBoardName      = 60
	maxBoardValue     = 30
	maxBoardFooter    = 160
	boardTitleFile    = "title.txt"
	boardSubtitleFile = "subtitle.txt"
	boardFooterFile   = "footer.txt"
	countLayout       = "2006-01-02"
)

// DaysPlaceholders are replaced by the days left until CountTo.
var DaysPlaceholders = []string{"{дни}", "{days}"}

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
	b.Title, b.Subtitle, b.Footer = oneLine(b.Title), oneLine(b.Subtitle), oneLine(b.Footer)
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
	if b.Title == "" && b.Subtitle == "" && len(b.Rows) == 0 {
		if strings.TrimSpace(b.Sheet) != "" {
			return errors.New("the table has no rows")
		}
		return errors.New("write a title or at least one row")
	}
	if utf8.RuneCountInString(b.Title) > maxBoardTitle || utf8.RuneCountInString(b.Subtitle) > maxBoardFooter ||
		utf8.RuneCountInString(b.Footer) > maxBoardFooter {
		return fmt.Errorf("the title may have up to %d characters and the other lines up to %d", maxBoardTitle, maxBoardFooter)
	}
	if b.QR != "" {
		var err error
		if b.QR, err = checkQRText(b.QR); err != nil {
			return err
		}
	}
	if b.Weather != nil {
		if strings.TrimSpace(b.Sheet) != "" {
			return errors.New("a board takes its rows from a table or from the weather, not both")
		}
		if err := b.Weather.normalize(); err != nil {
			return err
		}
		// The forecast's licence asks for credit wherever it is shown.
		if credit := i18n.T("Прогноза: ") + WeatherCredit; b.Footer == "" {
			b.Footer = credit
		} else if !strings.Contains(b.Footer, WeatherCredit) {
			b.Footer += " · " + credit
		}
	} else {
		b.WeatherError = ""
	}
	b.Sheet = strings.TrimSpace(b.Sheet)
	if b.Sheet != "" {
		if _, err := SheetCSVURL(b.Sheet); err != nil {
			return err
		}
	} else {
		b.SheetHeader, b.SheetError = false, ""
	}
	if b.CountTo != "" {
		if _, err := time.Parse(countLayout, b.CountTo); err != nil {
			return fmt.Errorf("invalid countdown date %q", b.CountTo)
		}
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

// Counts reports whether the board shows a countdown and must be drawn
// again every day.
func (b Board) Counts() bool { return b.CountTo != "" }

// DaysLeft is how many days remain from today's date to CountTo, never below 0.
func (b Board) DaysLeft(now time.Time) int {
	to, err := time.ParseInLocation(countLayout, b.CountTo, now.Location())
	if err != nil {
		return 0
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	// Round: a day with a DST change is 23 or 25 hours long.
	return max(0, int((to.Sub(today).Hours()+12)/24))
}

// Resolved returns the board with the countdown filled in for now.
func (b Board) Resolved(now time.Time) Board {
	if !b.Counts() {
		return b
	}
	days := strconv.Itoa(b.DaysLeft(now))
	fill := func(s string) string {
		for _, p := range DaysPlaceholders {
			s = strings.ReplaceAll(s, p, days)
		}
		return s
	}
	b.Title, b.Subtitle, b.Footer = fill(b.Title), fill(b.Subtitle), fill(b.Footer)
	rows := make([]BoardRow, len(b.Rows))
	for i, r := range b.Rows {
		rows[i] = BoardRow{Name: fill(r.Name), Value: fill(r.Value)}
	}
	b.Rows = rows
	return b
}

// QRPixels is the size to draw the board's QR code at; 0 without one.
func (b Board) QRPixels() int {
	if b.QR == "" {
		return 0
	}
	return min(b.W, b.H) * 26 / 100
}

// qrBeside reports whether the QR code goes to the right of the rows (a
// wide board) rather than under them.
func (b Board) qrBeside() bool { return b.W*5 >= b.H*6 }

// Job builds the render, like Slideshow.Job: ffmpeg runs in the job
// directory with the texts in Files and the font as SlideshowFont. image is
// the background picture's path and qr the code drawn at QRPixels; both may
// be empty.
func (b Board) Job(image, qr, out string) Job {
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
	left, right := margin, w-margin // where the rows and the footer go
	top, bottom := margin, h-margin
	qrPx := 0
	if qr != "" {
		qrPx = b.QRPixels()
		if b.qrBeside() {
			right -= qrPx + margin
		}
	}
	fitWidth := func(runes, width int) int { return int(float64(width) / (0.58 * float64(max(runes, 1)))) }
	text := func(file, color string, size int, x, y string) {
		fmt.Fprintf(&g, ",drawtext=fontfile=%s:textfile=%s:expansion=none:fontsize=%d:fontcolor=0x%s:x=%s:y=%s",
			SlideshowFont, file, size, hexOf(color), x, y)
	}
	centred := func(l, r int) string { return fmt.Sprintf("(%d+%d-text_w)/2", l, r) }

	if b.Footer != "" {
		// A small print on a narrow board stays small next to the rows.
		footerFS := max(12, min(h*4/100, w*35/1000, fitWidth(utf8.RuneCountInString(b.Footer), right-left)))
		files[boardFooterFile] = b.Footer
		bottom -= footerFS
		text(boardFooterFile, b.TextColor, footerFS, centred(left, right), strconv.Itoa(bottom))
		bottom -= footerFS / 2
	}
	qrX, qrY := 0, 0
	if qrPx > 0 {
		if b.qrBeside() {
			qrX, qrY = w-margin-qrPx, h-margin-qrPx
		} else {
			bottom -= qrPx
			qrX, qrY = (w-qrPx)/2, bottom
			bottom -= margin / 2
		}
	}

	titleFS, subFS, headH := 0, 0, 0
	if b.Title != "" {
		titleFS = min(h*11/100, w*12/100, fitWidth(utf8.RuneCountInString(b.Title), w-2*margin))
		headH = titleFS
	}
	if b.Subtitle != "" {
		subFS = min(h*6/100, fitWidth(utf8.RuneCountInString(b.Subtitle), w-2*margin))
		if titleFS > 0 {
			subFS = min(subFS, titleFS*3/4)
			headH += titleFS / 3
		}
		headH += subFS
	}
	n := len(b.Rows)
	if n > 0 && headH > 0 {
		headH += max(titleFS, subFS) / 2
	}
	fs, rowH := 0, 0.0
	if n > 0 {
		longest := 0
		for _, r := range b.Rows {
			longest = max(longest, utf8.RuneCountInString(r.Name)+utf8.RuneCountInString(r.Value)+3)
		}
		rowH = float64(bottom-top-headH) / float64(n)
		fs = min(int(rowH*0.55), h*7/100, fitWidth(longest, right-left))
		if titleFS > 0 {
			fs = min(fs, titleFS*3/4)
		}
		fs = max(fs, 10)
		// Few rows on a tall board stay together rather than spread out.
		rowH = min(rowH, float64(fs)*2.2)
	}
	// The heading and the rows sit together in the middle of the free space.
	top += (bottom - top - headH - int(rowH*float64(n))) / 2
	y := top
	if b.Title != "" {
		files[boardTitleFile] = b.Title
		text(boardTitleFile, b.TitleColor, titleFS, "(w-text_w)/2", strconv.Itoa(y))
		y += titleFS + titleFS/3
	}
	if b.Subtitle != "" {
		files[boardSubtitleFile] = b.Subtitle
		text(boardSubtitleFile, b.ValueColor, subFS, "(w-text_w)/2", strconv.Itoa(y))
	}
	top += headH
	line := max(1, fs/20)
	for i, r := range b.Rows {
		rowTop := float64(top) + rowH*float64(i)
		// Both texts sit on one baseline, whatever their letters.
		base := strconv.Itoa(int(rowTop+rowH/2+float64(fs)*0.35)) + "-ascent"
		if r.Name != "" {
			name := fmt.Sprintf("n%d.txt", i)
			files[name] = r.Name
			text(name, b.TextColor, fs, strconv.Itoa(left), base)
		}
		if r.Value != "" {
			value := fmt.Sprintf("v%d.txt", i)
			files[value] = r.Value
			text(value, b.ValueColor, fs, fmt.Sprintf("%d-text_w", right), base)
		}
		if i > 0 {
			fmt.Fprintf(&g, ",drawbox=x=%d:y=%d:w=%d:h=%d:color=0x%s@0.3:t=fill", left, int(rowTop), right-left, line, hexOf(b.ValueColor))
		}
	}
	last := "[t]"
	g.WriteString(last + ";\n")
	if qrPx > 0 {
		args = append(args, "-i", qr)
		fmt.Fprintf(&g, "%s[1:v]overlay=%d:%d[q];\n", last, qrX, qrY)
		last = "[q]"
	}
	g.WriteString(last + "format=rgb24[v]")
	files["graph.txt"] = g.String()
	args = append(args, "-/filter_complex", "graph.txt", "-map", "[v]", "-frames:v", "1", out)
	return Job{Args: args, Files: files}
}

func hexOf(c string) string { return strings.TrimPrefix(c, "#") }
