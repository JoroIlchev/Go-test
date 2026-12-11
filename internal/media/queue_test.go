package media

import (
	"context"
	"slices"
	"testing"
)

func ids(js []job) []int64 {
	out := []int64{}
	for _, j := range js {
		out = append(out, j.ID)
	}
	return out
}

// Clients take turns, the one served longest ago first: a client's long run
// of videos does not keep another client waiting behind all of them.
func TestLaneTakesTurns(t *testing.T) {
	const a, b, c = 1, 2, 3
	l := newLane()
	for _, id := range []int64{11, 12, 13} {
		l.push(job{ID: id, Client: a})
	}
	if j, _, _ := l.next(context.Background()); j.ID != 11 {
		t.Fatalf("first: %d", j.ID)
	}
	l.push(job{ID: 21, Client: b})
	l.push(job{ID: 12, Client: a}) // already waiting
	if got := ids(l.order()); !slices.Equal(got, []int64{21, 12, 13}) {
		t.Fatalf("while a's first converts: %v", got)
	}
	l.finish()
	if j, _, _ := l.next(context.Background()); j.ID != 21 {
		t.Fatalf("second: %d", j.ID)
	}
	l.push(job{ID: 31, Client: c})
	if got := ids(l.order()); !slices.Equal(got, []int64{31, 12, 13}) {
		t.Fatalf("a newcomer goes first: %v", got)
	}
	if !l.remove(12) || l.remove(12) {
		t.Fatal("remove")
	}
	if got := ids(l.order()); !slices.Equal(got, []int64{31, 13}) {
		t.Fatalf("after removing: %v", got)
	}
}

// The least work that makes a video safe.
func TestConvertPlan(t *testing.T) {
	w := func(codes ...string) []Warning {
		out := []Warning{}
		for _, c := range codes {
			level := "warn"
			if c == "codec" || c == "resolution" {
				level = "error"
			}
			out = append(out, Warning{Level: level, Code: c})
		}
		return out
	}
	for _, tc := range []struct {
		w    []Warning
		want string
	}{
		{w(), ""},
		{[]Warning{{Level: "info", Code: "converted"}}, ""},
		{w("container"), "remux"},
		{w("audio"), "audio"},
		{w("container", "audio"), "audio"},
		{w("container", "fps"), "encode"},
		{w("audio", "codec"), "encode"},
		{w("resolution"), "encode"},
		{w("bitrate"), "encode"},
	} {
		if got := ConvertPlan(tc.w); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.w, got, tc.want)
		}
	}
}
