package admin_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"marquee/internal/media"
)

// toServer sends every request to a local test server instead of the
// weather and map services.
type toServer struct{ url *url.URL }

func (s toServer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Scheme, r.URL.Host = s.url.Scheme, s.url.Host
	return http.DefaultTransport.RoundTrip(r)
}

// A weather board shows the forecast for a place and is drawn again when the
// forecast changes.
func TestWeatherBoard(t *testing.T) {
	if media.FindTools("").FFmpeg == "" {
		t.Skip("ffmpeg not available")
	}
	if _, err := media.FindFont(media.Fonts["arial"]); err != nil {
		t.Skip(err)
	}
	var mu sync.Mutex
	temp, agent := -3.0, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		agent = r.UserAgent()
		if r.URL.Path == "/search" {
			fmt.Fprint(w, `[{"name":"Банско","display_name":"Банско, Благоевград, България","lat":"41.8344086","lon":"23.4841698"}]`)
			return
		}
		var ts []string
		start := time.Now().UTC().Truncate(time.Hour)
		for h := 0; h < 96; h += 3 {
			ts = append(ts, fmt.Sprintf(`{"time":%q,"data":{"instant":{"details":{"air_temperature":%g}},"next_1_hours":{"summary":{"symbol_code":"clearsky_day"}}}}`,
				start.Add(time.Duration(h)*time.Hour).Format(time.RFC3339), temp+float64(h%12)))
		}
		fmt.Fprintf(w, `{"properties":{"timeseries":[%s]}}`, strings.Join(ts, ","))
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)

	e := newEnv(t)
	e.worker.SetWebClient(&http.Client{Transport: toServer{u}})
	root := e.login("root@hub")
	gym := root.mustNode(nil, "client", "Gym")

	var places []struct {
		Name     string
		Lat, Lon float64
	}
	root.mustDo("GET", "/api/places?q="+url.QueryEscape("Банско"), nil, http.StatusOK, &places)
	if len(places) != 1 || places[0].Name != "Банско" || places[0].Lat != 41.8344086 {
		t.Fatalf("places: %+v", places)
	}
	if !strings.HasPrefix(agent, "marquee-hub") {
		t.Errorf("the services see who asks: %q", agent)
	}

	wx := map[string]any{"place": "Банско", "lat": places[0].Lat, "lon": places[0].Lon, "days": 2}
	var preview struct {
		Subtitle string
		Rows     []struct{ Name, Value string }
	}
	root.mustDo("POST", "/api/media/weather", map[string]any{"node_id": gym, "weather": wx}, http.StatusOK, &preview)
	if !strings.HasPrefix(preview.Subtitle, "Сега -3°") || len(preview.Rows) != 2 {
		t.Fatalf("preview: %+v", preview)
	}

	var m struct{ ID int64 }
	board := map[string]any{"w": 634, "h": 1080, "title": "Времето", "weather": wx}
	if code, body := root.do("POST", "/api/media/board", map[string]any{"node_id": gym, "board": board}, &m); code != http.StatusAccepted {
		t.Fatalf("make a weather board: %d %s", code, body)
	}
	first := root.waitReady(gym, m.ID, 20*time.Second)

	read := func() (b struct {
		Subtitle     string
		Footer       string
		WeatherError string `json:"weather_error"`
	}) {
		var got struct{ Board any }
		got.Board = &b
		root.mustDo("GET", "/api/media/"+itoa(m.ID)+"/board", nil, http.StatusOK, &got)
		return
	}
	if b := read(); !strings.HasPrefix(b.Subtitle, "Сега -3°") || b.Footer != "Прогноза: MET Norway" {
		t.Fatalf("board: %+v", b)
	}

	mu.Lock()
	temp = 4
	mu.Unlock()
	e.worker.RefreshWeather(context.Background())
	second := root.waitReady(gym, m.ID, 5*time.Second)
	if b := read(); second.SHA256 == first.SHA256 || !strings.HasPrefix(b.Subtitle, "Сега 4°") {
		t.Fatalf("the new forecast is not drawn: %+v", b)
	}

	srv.Close()
	e.worker.RefreshWeather(context.Background())
	if b := read(); b.WeatherError == "" || !strings.HasPrefix(b.Subtitle, "Сега 4°") {
		t.Fatalf("a failed read keeps the last forecast with a note: %+v", b)
	}
}
