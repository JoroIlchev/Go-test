package media

import (
	"strings"
	"testing"
	"time"
)

// A trimmed MET Norway answer: hourly near now, then every 6 hours.
const metSample = `{"properties":{"timeseries":[
{"time":"2026-12-01T08:00:00Z","data":{"instant":{"details":{"air_temperature":-7.5}},"next_1_hours":{"summary":{"symbol_code":"fair_day"}}}},
{"time":"2026-12-01T09:00:00Z","data":{"instant":{"details":{"air_temperature":-6.2}},"next_1_hours":{"summary":{"symbol_code":"clearsky_day"}}}},
{"time":"2026-12-01T22:30:00Z","data":{"instant":{"details":{"air_temperature":-9}},"next_6_hours":{"summary":{"symbol_code":"clearsky_night"}}}},
{"time":"2026-12-02T04:00:00Z","data":{"instant":{"details":{"air_temperature":-8.4}},"next_6_hours":{"summary":{"symbol_code":"cloudy"}}}},
{"time":"2026-12-02T10:00:00Z","data":{"instant":{"details":{"air_temperature":2.6}},"next_6_hours":{"summary":{"symbol_code":"lightsnowshowers_day"}}}},
{"time":"2026-12-02T16:00:00Z","data":{"instant":{"details":{"air_temperature":0.4}},"next_6_hours":{"summary":{"symbol_code":"snow"}}}},
{"time":"2026-12-03T10:00:00Z","data":{"instant":{"details":{"air_temperature":7}},"next_6_hours":{"summary":{"symbol_code":"heavyrainandthunder"}}}},
{"time":"2026-12-03T12:00:00Z","data":{"instant":{"details":{}}}}
]}}`

func TestParseForecast(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Sofia")
	if err != nil {
		t.Skip(err)
	}
	now := time.Date(2026, 12, 1, 10, 20, 0, 0, loc) // 08:20 UTC
	f, err := ParseForecast(strings.NewReader(metSample), loc, now)
	if err != nil {
		t.Fatal(err)
	}
	if f.Now != -7.5 || f.NowSymbol != "fair_day" {
		t.Errorf("now: %v %s", f.Now, f.NowSymbol)
	}
	// 22:30 UTC on the 1st is already the 2nd in Sofia.
	want := []DayForecast{{"2026-12-02", -9, 2.6, "lightsnowshowers_day"}, {"2026-12-03", 7, 7, "heavyrainandthunder"}}
	if len(f.Days) != len(want) {
		t.Fatalf("days: %+v", f.Days)
	}
	for i := range want {
		if f.Days[i] != want[i] {
			t.Errorf("day %d: %+v, want %+v", i, f.Days[i], want[i])
		}
	}

	b := Board{Title: "Банско", Weather: &BoardWeather{Lat: 41.83440861, Lon: 23.4841698, Days: 1}}
	if err := b.Normalize(); err != nil {
		t.Fatal(err)
	}
	f.Apply(&b)
	if b.Subtitle != "Сега -8° · предимно ясно" || len(b.Rows) != 1 || b.Rows[0] != (BoardRow{"Сряда · слаб сняг", "-9° / 3°"}) {
		t.Errorf("board: %q %+v", b.Subtitle, b.Rows)
	}
	if b.Weather.Lat != 41.8344 || b.Footer != "Прогноза: MET Norway" {
		t.Errorf("normalized: %+v %q", b.Weather, b.Footer)
	}
	b.Footer = "Хубав ден!"
	if b.Normalize(); b.Footer != "Хубав ден! · Прогноза: MET Norway" {
		t.Errorf("the credit is added to a footer: %q", b.Footer)
	}

	if _, err := ParseForecast(strings.NewReader(`{"properties":{"timeseries":[]}}`), loc, now); err == nil {
		t.Error("an empty forecast is accepted")
	}
}

func TestWeatherText(t *testing.T) {
	for symbol, want := range map[string]string{
		"clearsky_night": "ясно", "partlycloudy_day": "разкъсана облачност", "heavyrain": "силен дъжд",
		"lightsleetshowers_day": "суграшица", "rainandthunder": "гръмотевици", "fog": "мъгла", "cloudy": "облачно", "": "",
	} {
		if got := WeatherText(symbol); got != want {
			t.Errorf("%s: %q, want %q", symbol, got, want)
		}
	}
}

func TestWeatherNormalize(t *testing.T) {
	for name, wb := range map[string]BoardWeather{
		"no place": {}, "lat": {Lat: 91, Lon: 1}, "days": {Lat: 42, Lon: 23, Days: 9},
	} {
		b := Board{Title: "x", Weather: &wb}
		if err := b.Normalize(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	b := Board{Title: "x", Sheet: "https://example.com/a.csv", Weather: &BoardWeather{Lat: 42, Lon: 23}}
	if err := b.Normalize(); err == nil {
		t.Error("a table and the weather together")
	}
}
