package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"marquee/internal/i18n"
)

// A weather board shows the forecast for a place: now in the subtitle, the
// next days as rows. The hub reads the forecast from MET Norway (free, also
// for commercial use, with credit on the board) every WeatherEvery and draws
// the board again when it changes.

// BoardWeather is where a weather board's forecast is for.
type BoardWeather struct {
	Place string  `json:"place"`
	Lat   float64 `json:"lat"`
	Lon   float64 `json:"lon"`
	Days  int     `json:"days"` // next days shown as rows
}

const (
	maxWeatherDays = 5
	maxPlace       = 80
	// WeatherEvery is how often the hub reads the forecasts again; MET
	// Norway updates them about once an hour.
	WeatherEvery = 30 * time.Minute
	metURL       = "https://api.met.no/weatherapi/locationforecast/2.0/compact"
	placesURL    = "https://nominatim.openstreetmap.org/search"
	// WeatherCredit is required on every board by the forecast's licence.
	WeatherCredit = "MET Norway"
)

// UserAgent identifies the hub to the weather and map services, which
// refuse anonymous clients.
var UserAgent = "marquee-hub (+https://github.com/JoroIlchev/Go-test)"

func (wb *BoardWeather) normalize() error {
	wb.Place = strings.Join(strings.Fields(wb.Place), " ")
	if utf8.RuneCountInString(wb.Place) > maxPlace {
		return fmt.Errorf("the place may have up to %d characters", maxPlace)
	}
	if math.IsNaN(wb.Lat) || math.IsNaN(wb.Lon) || wb.Lat < -90 || wb.Lat > 90 || wb.Lon < -180 || wb.Lon > 180 || wb.Lat == 0 && wb.Lon == 0 {
		return errors.New("choose a place for the forecast")
	}
	// The service asks for at most 4 decimals (about 10 m), which also lets
	// boards for the same place share a read.
	wb.Lat, wb.Lon = math.Round(wb.Lat*1e4)/1e4, math.Round(wb.Lon*1e4)/1e4
	if wb.Days == 0 {
		wb.Days = 3
	}
	if wb.Days < 1 || wb.Days > maxWeatherDays {
		return fmt.Errorf("the forecast shows 1 to %d days", maxWeatherDays)
	}
	return nil
}

// Forecast is what a weather board shows.
type Forecast struct {
	Now       float64       `json:"now"`
	NowSymbol string        `json:"now_symbol"`
	Days      []DayForecast `json:"days"`
}

type DayForecast struct {
	Date   string  `json:"date"` // 2006-01-02, local
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
	Symbol string  `json:"symbol"`
}

type metForecast struct {
	Properties struct {
		Timeseries []struct {
			Time time.Time `json:"time"`
			Data struct {
				Instant struct {
					Details struct {
						AirTemperature *float64 `json:"air_temperature"`
					} `json:"details"`
				} `json:"instant"`
				Next1 *metSummary `json:"next_1_hours"`
				Next6 *metSummary `json:"next_6_hours"`
			} `json:"data"`
		} `json:"timeseries"`
	} `json:"properties"`
}

type metSummary struct {
	Summary struct {
		SymbolCode string `json:"symbol_code"`
	} `json:"summary"`
}

// ParseForecast reads a MET Norway compact forecast: the temperature now and,
// per local day after today, the lowest and highest temperature and the
// weather around midday.
func ParseForecast(r io.Reader, loc *time.Location, now time.Time) (Forecast, error) {
	var mf metForecast
	if err := json.NewDecoder(io.LimitReader(r, 4<<20)).Decode(&mf); err != nil {
		return Forecast{}, errors.New("the forecast could not be read")
	}
	f := Forecast{Days: []DayForecast{}}
	type day struct {
		min, max   float64
		symbol     string
		symbolDist float64 // hours from midday of the symbol's time
		seen       bool
	}
	days := map[string]*day{}
	nowSet := false
	today := now.In(loc).Format(countLayout)
	for _, ts := range mf.Properties.Timeseries {
		temp := ts.Data.Instant.Details.AirTemperature
		if temp == nil {
			continue
		}
		symbol := ""
		if ts.Data.Next1 != nil {
			symbol = ts.Data.Next1.Summary.SymbolCode
		} else if ts.Data.Next6 != nil {
			symbol = ts.Data.Next6.Summary.SymbolCode
		}
		if !nowSet && !ts.Time.Before(now.Add(-time.Hour)) {
			f.Now, f.NowSymbol, nowSet = *temp, symbol, true
		}
		local := ts.Time.In(loc)
		key := local.Format(countLayout)
		if key <= today {
			continue
		}
		d := days[key]
		if d == nil {
			d = &day{min: *temp, max: *temp, symbolDist: 99}
			days[key] = d
		}
		d.min, d.max, d.seen = min(d.min, *temp), max(d.max, *temp), true
		if dist := math.Abs(float64(local.Hour()) - 12); symbol != "" && dist < d.symbolDist {
			d.symbol, d.symbolDist = symbol, dist
		}
	}
	if !nowSet {
		return Forecast{}, errors.New("the forecast is empty")
	}
	keys := make([]string, 0, len(days))
	for k := range days {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		d := days[k]
		f.Days = append(f.Days, DayForecast{Date: k, Min: d.min, Max: d.max, Symbol: d.symbol})
	}
	return f, nil
}

// FetchForecast reads the forecast for wb from MET Norway.
func FetchForecast(ctx context.Context, client *http.Client, wb BoardWeather, loc *time.Location) (Forecast, error) {
	q := url.Values{}
	q.Set("lat", strconv.FormatFloat(wb.Lat, 'f', 4, 64))
	q.Set("lon", strconv.FormatFloat(wb.Lon, 'f', 4, 64))
	resp, err := webGet(ctx, client, metURL+"?"+q.Encode())
	if err != nil {
		return Forecast{}, errors.New("the forecast could not be read")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Forecast{}, errors.New("the forecast could not be read")
	}
	return ParseForecast(resp.Body, loc, time.Now())
}

func webGet(ctx context.Context, client *http.Client, u string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	return client.Do(req)
}

// Place is a search result for a weather board's place.
type Place struct {
	Name   string  `json:"name"`
	Detail string  `json:"detail"`
	Lat    float64 `json:"lat"`
	Lon    float64 `json:"lon"`
}

// SearchPlaces finds towns and addresses by name on OpenStreetMap.
func SearchPlaces(ctx context.Context, client *http.Client, query, lang string) ([]Place, error) {
	q := url.Values{}
	q.Set("q", query)
	q.Set("format", "jsonv2")
	q.Set("limit", "6")
	q.Set("accept-language", lang)
	resp, err := webGet(ctx, client, placesURL+"?"+q.Encode())
	if err != nil {
		return nil, errors.New("the place search is not available")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("the place search is not available")
	}
	var found []struct {
		Name        string `json:"name"`
		DisplayName string `json:"display_name"`
		Lat         string `json:"lat"`
		Lon         string `json:"lon"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&found); err != nil {
		return nil, errors.New("the place search is not available")
	}
	places := []Place{}
	for _, p := range found {
		lat, err1 := strconv.ParseFloat(p.Lat, 64)
		lon, err2 := strconv.ParseFloat(p.Lon, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		name := p.Name
		if name == "" {
			name, _, _ = strings.Cut(p.DisplayName, ",")
		}
		places = append(places, Place{Name: name, Detail: p.DisplayName, Lat: lat, Lon: lon})
	}
	return places, nil
}

// WeatherText names a MET Norway weather symbol in the hub's language.
func WeatherText(symbol string) string {
	base, _, _ := strings.Cut(symbol, "_")
	light, heavy := strings.HasPrefix(base, "light"), strings.HasPrefix(base, "heavy")
	switch {
	case base == "":
		return ""
	case strings.Contains(base, "thunder"):
		return i18n.T("гръмотевици")
	case strings.Contains(base, "sleet"):
		return i18n.T("суграшица")
	case strings.Contains(base, "snow") && light:
		return i18n.T("слаб сняг")
	case strings.Contains(base, "snow") && heavy:
		return i18n.T("силен сняг")
	case strings.Contains(base, "snow"):
		return i18n.T("сняг")
	case strings.Contains(base, "rain") && light:
		return i18n.T("слаб дъжд")
	case strings.Contains(base, "rain") && heavy:
		return i18n.T("силен дъжд")
	case strings.Contains(base, "rain"):
		return i18n.T("дъжд")
	case base == "clearsky":
		return i18n.T("ясно")
	case base == "fair":
		return i18n.T("предимно ясно")
	case base == "partlycloudy":
		return i18n.T("разкъсана облачност")
	case base == "fog":
		return i18n.T("мъгла")
	default:
		return i18n.T("облачно")
	}
}

var weekdays = [...]string{"Неделя", "Понеделник", "Вторник", "Сряда", "Четвъртък", "Петък", "Събота"}

func degrees(t float64) string { return strconv.Itoa(int(math.Round(t))) + "°" }

// Apply writes the forecast on b: now in the subtitle, the next days as
// rows ("Сряда · ясно", "-3° / 5°").
func (f Forecast) Apply(b *Board) {
	now := degrees(f.Now)
	if s := WeatherText(f.NowSymbol); s != "" {
		now += " · " + s
	}
	b.Subtitle = fmt.Sprintf(i18n.T("Сега %s"), now)
	rows := []BoardRow{}
	for _, d := range f.Days {
		if b.Weather != nil && len(rows) == b.Weather.Days {
			break
		}
		date, err := time.Parse(countLayout, d.Date)
		if err != nil {
			continue
		}
		name := i18n.T(weekdays[date.Weekday()])
		if s := WeatherText(d.Symbol); s != "" {
			name += " · " + s
		}
		rows = append(rows, BoardRow{Name: name, Value: degrees(d.Min) + " / " + degrees(d.Max)})
	}
	b.Rows = rows
}
