package media

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSheetCSVURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://docs.google.com/spreadsheets/d/1AbC_d-9/edit#gid=42":         "https://docs.google.com/spreadsheets/d/1AbC_d-9/export?format=csv&gid=42",
		"https://docs.google.com/spreadsheets/d/1AbC_d-9/edit?usp=sharing":    "https://docs.google.com/spreadsheets/d/1AbC_d-9/export?format=csv",
		"https://docs.google.com/spreadsheets/d/1AbC_d-9":                     "https://docs.google.com/spreadsheets/d/1AbC_d-9/export?format=csv",
		"https://docs.google.com/spreadsheets/d/e/2PACX-1x/pubhtml?gid=7":     "https://docs.google.com/spreadsheets/d/e/2PACX-1x/pub?gid=7&output=csv",
		"https://docs.google.com/spreadsheets/d/e/2PACX-1x/pub?output=csv":    "https://docs.google.com/spreadsheets/d/e/2PACX-1x/pub?output=csv",
		"  https://example.com/prices.csv?k=1  ":                              "https://example.com/prices.csv?k=1",
		"https://docs.google.com/spreadsheets/d/1AbC/htmlview?gid=0#gid=3":    "https://docs.google.com/spreadsheets/d/1AbC/export?format=csv&gid=0",
	} {
		if got, err := SheetCSVURL(in); err != nil || got != want {
			t.Errorf("%s: %q %v, want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "ftp://x/a.csv", "prices.csv", "https://docs.google.com/document/d/1/edit", "https://u:p@example.com/a.csv"} {
		if got, err := SheetCSVURL(bad); err == nil {
			t.Errorf("%q accepted as %q", bad, got)
		}
	}
}

func TestParseSheetRows(t *testing.T) {
	csv := "\xef\xbb\xbfЯстие,Цена,Бележка\r\nСупа,\"4,50 лв\",топла\r\n,,\r\n\"Салата   Шопска\",6 лв\r\nСамо име\r\n"
	rows, err := ParseSheetRows(strings.NewReader(csv), true)
	want := []BoardRow{{"Супа", "4,50 лв"}, {"Салата Шопска", "6 лв"}, {"Само име", ""}}
	if err != nil || len(rows) != len(want) {
		t.Fatalf("%+v %v", rows, err)
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("row %d: %+v, want %+v", i, rows[i], want[i])
		}
	}
	if rows, _ := ParseSheetRows(strings.NewReader(csv), false); rows[0].Name != "Ястие" {
		t.Errorf("without a header the first row is a row: %+v", rows[0])
	}

	long := strings.Repeat("я", 100) + "," + strings.Repeat("1", 50) + "\n" + strings.Repeat("a,b\n", 40)
	rows, _ = ParseSheetRows(strings.NewReader(long), false)
	if len(rows) != maxBoardRows || len([]rune(rows[0].Name)) != maxBoardName || len(rows[0].Value) != maxBoardValue {
		t.Errorf("long tables are cut to fit: %d rows, %q", len(rows), rows[0])
	}
}

func TestFetchSheet(t *testing.T) {
	body, ctype := "Кафе,2 лв\n", "text/csv"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", ctype)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	ctx := context.Background()

	if _, err := FetchSheet(ctx, SafeSheetClient(), srv.URL, false); err == nil || !strings.Contains(err.Error(), "local address") {
		t.Fatalf("the safe client reads the local machine: %v", err)
	}
	rows, err := FetchSheet(ctx, srv.Client(), srv.URL, false)
	if err != nil || len(rows) != 1 || rows[0] != (BoardRow{"Кафе", "2 лв"}) {
		t.Fatalf("%+v %v", rows, err)
	}
	ctype = "text/html; charset=utf-8"
	if _, err := FetchSheet(ctx, srv.Client(), srv.URL, false); err == nil || err.Error() != "the table is not shared" {
		t.Fatalf("a sign-in page is read as a table: %v", err)
	}
}
