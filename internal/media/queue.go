package media

import (
	"context"
	"sync"
	"time"
)

// A lane is one line of work with one file at a time in it. Files wait per
// client and the clients take turns, the one served longest ago first, so one
// client's twenty videos do not hold up another client's one.
type lane struct {
	mu     sync.Mutex
	wake   chan struct{}
	turns  []int64         // clients with files waiting, in the order they came
	jobs   map[int64][]job // waiting files per client, oldest first
	served map[int64]int   // when each client last had a file taken, as a count
	count  int
	queued map[int64]bool     // ids waiting
	cur    *job               // the file being worked on
	stop   context.CancelFunc // stops it
	done   chan struct{}      // closed when the work on it has ended
	frac   float64            // how far it is, 0..1, when that is known
	start  time.Time
}

// job is a file in a lane; DurationMS is its video's length, what the time
// it takes is judged from.
type job struct {
	ID, Client, DurationMS int64
}

func newLane() *lane {
	return &lane{wake: make(chan struct{}, 1), jobs: map[int64][]job{}, queued: map[int64]bool{}, served: map[int64]int{}}
}

// push adds j behind the client's other files, unless it is waiting already.
func (l *lane) push(j job) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.queued[j.ID] || (l.cur != nil && l.cur.ID == j.ID) {
		return
	}
	l.queued[j.ID] = true
	if len(l.jobs[j.Client]) == 0 {
		l.turns = append(l.turns, j.Client)
	}
	l.jobs[j.Client] = append(l.jobs[j.Client], j)
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

// whose picks, among clients waiting, the one served longest ago; never
// served comes first, and a tie goes to the one that came first.
func whose(turns []int64, served map[int64]int) int {
	best := 0
	for i, c := range turns {
		if served[c] < served[turns[best]] {
			best = i
		}
	}
	return best
}

// order is the waiting files in the order they will be taken.
func (l *lane) order() []job {
	jobs := map[int64][]job{}
	for c, js := range l.jobs {
		jobs[c] = js
	}
	served := map[int64]int{}
	for c, n := range l.served {
		served[c] = n
	}
	turns := append([]int64{}, l.turns...)
	count := l.count
	var out []job
	for len(turns) > 0 {
		i := whose(turns, served)
		c := turns[i]
		out = append(out, jobs[c][0])
		count++
		served[c] = count
		if jobs[c] = jobs[c][1:]; len(jobs[c]) == 0 {
			turns = append(turns[:i:i], turns[i+1:]...)
		}
	}
	return out
}

// next takes the file whose turn it is and makes it the current one; ok is
// false when nothing waits.
func (l *lane) next(ctx context.Context) (j job, item context.Context, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.turns) == 0 {
		return job{}, nil, false
	}
	i := whose(l.turns, l.served)
	c := l.turns[i]
	j = l.jobs[c][0]
	l.count++
	l.served[c] = l.count
	if l.jobs[c] = l.jobs[c][1:]; len(l.jobs[c]) == 0 {
		delete(l.jobs, c)
		l.turns = append(l.turns[:i:i], l.turns[i+1:]...)
	}
	delete(l.queued, j.ID)
	item, l.stop = context.WithCancel(ctx)
	l.cur, l.done, l.frac, l.start = &j, make(chan struct{}), 0, time.Now()
	return j, item, true
}

// finish ends the work on the current file.
func (l *lane) finish() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.stop()
	close(l.done)
	l.cur, l.stop, l.done = nil, nil, nil
}

// remove drops a waiting file; false if it was not waiting.
func (l *lane) remove(id int64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.queued[id] {
		return false
	}
	delete(l.queued, id)
	for c, js := range l.jobs {
		for i, j := range js {
			if j.ID != id {
				continue
			}
			if l.jobs[c] = append(js[:i:i], js[i+1:]...); len(l.jobs[c]) == 0 {
				delete(l.jobs, c)
				for k, t := range l.turns {
					if t == c {
						l.turns = append(l.turns[:k:k], l.turns[k+1:]...)
						break
					}
				}
			}
			return true
		}
	}
	return true
}

// halt stops the current file if it is id and waits for its work to end;
// false if it is still at work after a while.
func (l *lane) halt(id int64) bool {
	l.mu.Lock()
	if l.cur == nil || l.cur.ID != id {
		l.mu.Unlock()
		return true
	}
	stop, done := l.stop, l.done
	l.mu.Unlock()
	stop()
	select {
	case <-done:
		return true
	case <-time.After(30 * time.Second):
		return false
	}
}

func (l *lane) setFrac(f float64) {
	l.mu.Lock()
	l.frac = f
	l.mu.Unlock()
}

type laneKey struct{}

// reportTo lets the work under ctx tell its lane how far it is.
func reportTo(ctx context.Context, l *lane) context.Context {
	return context.WithValue(ctx, laneKey{}, l)
}

func report(ctx context.Context, frac float64) {
	if l, ok := ctx.Value(laneKey{}).(*lane); ok {
		l.setFrac(frac)
	}
}

// Status is where a file stands while the hub processes it.
type Status struct {
	Step     string        // "queued", "check" or "convert"; "" when the worker does not have it
	Progress float64       // how far a conversion is, 0..1
	Position int           // its place among the conversions waiting, from 1
	ETA      time.Duration // until it is done, roughly; 0 when unknown
}

// Status tells what the worker is doing to item id.
func (w *Worker) Status(id int64) Status {
	if st, ok := w.heavyStatus(id); ok {
		return st
	}
	q := w.quick
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.cur != nil && q.cur.ID == id {
		return Status{Step: "check"}
	}
	if q.queued[id] {
		return Status{Step: "queued"}
	}
	return Status{}
}

func (w *Worker) heavyStatus(id int64) (Status, bool) {
	h := w.heavy
	h.mu.Lock()
	defer h.mu.Unlock()
	speed := w.encodeSpeed()
	// What is left of the conversion under way.
	var left time.Duration
	if h.cur != nil {
		est := time.Duration(float64(h.cur.DurationMS)*speed) * time.Millisecond
		if h.frac > 0.02 {
			est = time.Duration(float64(time.Since(h.start)) / h.frac)
		}
		left = max(est-time.Since(h.start), 0)
		if h.cur.ID == id {
			return Status{Step: "convert", Progress: h.frac, ETA: left}, true
		}
	}
	if !h.queued[id] {
		return Status{}, false
	}
	for i, j := range h.order() {
		left += time.Duration(float64(j.DurationMS)*speed) * time.Millisecond
		if j.ID == id {
			return Status{Step: "queued", Position: i + 1, ETA: left}, true
		}
	}
	return Status{Step: "queued"}, true
}

// encodeSpeed is how long a conversion has taken per second of video lately.
func (w *Worker) encodeSpeed() float64 {
	w.speedMu.Lock()
	defer w.speedMu.Unlock()
	return w.speed
}

// learnSpeed folds a finished conversion into encodeSpeed.
func (w *Worker) learnSpeed(took time.Duration, durationMS int64) {
	if durationMS < 2000 {
		return
	}
	w.speedMu.Lock()
	defer w.speedMu.Unlock()
	w.speed = 0.7*w.speed + 0.3*float64(took.Milliseconds())/float64(durationMS)
}
