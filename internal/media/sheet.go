package media

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

// A board can take its rows from a table on the web: a Google Sheet shared
// with "anyone with the link" or any CSV link. The first column is the name,
// the second the value. The hub reads it every few minutes and draws the
// board again when the rows change, so a price changed in the table reaches
// the screens without opening the admin.

const (
	maxSheetLink  = 1000
	maxSheetBytes = 1 << 20
	sheetTimeout  = 20 * time.Second
	// SheetEvery is how often the hub reads the tables again.
	SheetEvery = 5 * time.Minute
)

var (
	googleSheet     = regexp.MustCompile(`^/spreadsheets/d/([A-Za-z0-9_-]+)(?:/|$)`)
	googlePublished = regexp.MustCompile(`^/spreadsheets/d/e/([A-Za-z0-9_-]+)(?:/|$)`)
	googleGid       = regexp.MustCompile(`(?:^|[#&?])gid=(\d+)`)
)

// SheetCSVURL turns the link a user pasted into one that answers CSV: a
// Google Sheet's edit or published link becomes its CSV export of the same
// tab; any other link is read as CSV as it is.
func SheetCSVURL(link string) (string, error) {
	link = strings.TrimSpace(link)
	if link == "" || len(link) > maxSheetLink {
		return "", errors.New("invalid table link")
	}
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return "", errors.New("invalid table link")
	}
	if u.Hostname() != "docs.google.com" {
		return u.String(), nil
	}
	gid := ""
	if m := googleGid.FindStringSubmatch(u.RawQuery + "#" + u.Fragment); m != nil {
		gid = m[1]
	}
	q := url.Values{}
	if m := googlePublished.FindStringSubmatch(u.Path); m != nil {
		q.Set("output", "csv")
		if gid != "" {
			q.Set("gid", gid)
		}
		if single := u.Query().Get("single"); single != "" {
			q.Set("single", single)
		}
		return "https://docs.google.com/spreadsheets/d/e/" + m[1] + "/pub?" + q.Encode(), nil
	}
	if m := googleSheet.FindStringSubmatch(u.Path); m != nil {
		q.Set("format", "csv")
		if gid != "" {
			q.Set("gid", gid)
		}
		return "https://docs.google.com/spreadsheets/d/" + m[1] + "/export?" + q.Encode(), nil
	}
	return "", errors.New("invalid table link")
}

// ParseSheetRows reads the board rows from CSV: the first column is the
// name, the second the value, the rest is ignored. With header the first
// row holds the column names and is skipped. Empty rows are dropped, texts
// too long for a board are cut, and only the first rows that fit are kept.
func ParseSheetRows(r io.Reader, header bool) ([]BoardRow, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	rows := []BoardRow{}
	for first := true; ; first = false {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errors.New("the table is not CSV")
		}
		if first && len(rec) > 0 {
			rec[0] = strings.TrimPrefix(rec[0], string(rune(0xfeff)))
		}
		if first && header {
			continue
		}
		cell := func(i, limit int) string {
			if i >= len(rec) {
				return ""
			}
			s := strings.Join(strings.Fields(rec[i]), " ")
			if utf8.RuneCountInString(s) > limit {
				s = string([]rune(s)[:limit])
			}
			return s
		}
		row := BoardRow{Name: cell(0, maxBoardName), Value: cell(1, maxBoardValue)}
		if row.Name == "" && row.Value == "" {
			continue
		}
		if len(rows) == maxBoardRows {
			break
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// SafeWebClient reads tables and forecasts from the internet only: it
// refuses to connect to the hub's own machine or the local network, so a
// link cannot be used to look inside it.
func SafeWebClient() *http.Client {
	checked := &net.Dialer{Timeout: 10 * time.Second, Control: func(network, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		if ip := net.ParseIP(host); ip == nil || localIP(ip) {
			return errLocal
		}
		return nil
	}}
	plain := &net.Dialer{Timeout: 10 * time.Second}
	// A proxy set in the environment connects for the hub, so the link's
	// address is checked before the request goes to it.
	var mu sync.Mutex
	proxies := map[string]bool{}
	proxy := func(req *http.Request) (*url.URL, error) {
		p, err := http.ProxyFromEnvironment(req)
		if p == nil || err != nil {
			return p, err
		}
		if err := checkHost(req.Context(), req.URL.Hostname()); err != nil {
			return nil, err
		}
		port := p.Port()
		if port == "" {
			port = map[string]string{"https": "443"}[p.Scheme]
		}
		if port == "" {
			port = "80"
		}
		mu.Lock()
		proxies[net.JoinHostPort(p.Hostname(), port)] = true
		mu.Unlock()
		return p, nil
	}
	dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
		mu.Lock()
		toProxy := proxies[addr]
		mu.Unlock()
		if toProxy {
			return plain.DialContext(ctx, network, addr)
		}
		return checked.DialContext(ctx, network, addr)
	}
	return &http.Client{
		Timeout: sheetTimeout,
		Transport: &http.Transport{
			Proxy:                 proxy,
			DialContext:           dial,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 15 * time.Second,
			MaxIdleConns:          4,
			IdleConnTimeout:       time.Minute,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			return nil
		},
	}
}

var errLocal = errors.New("the table link points to a local address")

func localIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsInterfaceLocalMulticast()
}

// checkHost refuses a host on the hub's machine or the local network. A
// name the hub cannot look up itself passes: only the proxy can.
func checkHost(ctx context.Context, host string) error {
	if ip := net.ParseIP(host); ip != nil {
		if localIP(ip) {
			return errLocal
		}
		return nil
	}
	if strings.EqualFold(host, "localhost") || !strings.Contains(host, ".") {
		return errLocal
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil
	}
	for _, ip := range ips {
		if localIP(ip.IP) {
			return errLocal
		}
	}
	return nil
}

// FetchSheet reads the board rows from the table at link.
func FetchSheet(ctx context.Context, client *http.Client, link string, header bool) ([]BoardRow, error) {
	src, err := SheetCSVURL(link)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil {
		return nil, errors.New("invalid table link")
	}
	req.Header.Set("Accept", "text/csv, text/plain;q=0.9")
	resp, err := client.Do(req)
	if err != nil {
		if strings.Contains(err.Error(), "local address") {
			return nil, errors.New("the table link points to a local address")
		}
		return nil, errors.New("the table could not be opened")
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden ||
		resp.StatusCode == http.StatusNotFound && resp.Request.URL.Hostname() == "docs.google.com":
		return nil, errors.New("the table is not shared")
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("the table answered %d", resp.StatusCode)
	}
	// A private Google Sheet sends the browser to a sign-in page instead.
	if ct, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type")); ct == "text/html" {
		return nil, errors.New("the table is not shared")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxSheetBytes+1))
	if err != nil {
		return nil, errors.New("the table could not be opened")
	}
	if len(body) > maxSheetBytes {
		return nil, errors.New("the table is too big")
	}
	return ParseSheetRows(strings.NewReader(string(body)), header)
}
