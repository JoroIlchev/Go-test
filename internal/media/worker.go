package media

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"marquee/internal/i18n"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"marquee/internal/store"
)

// Worker processes media in two lanes, one file at a time in each. The quick
// lane checks uploads, makes thumbnails, shrinks images and repackages
// videos; the heavy one re-encodes videos and renders slideshows, which can
// take minutes. So a check never waits behind somebody's long video, and a
// small machine runs at most one encode at a time.
type Worker struct {
	store   *store.Store
	storage *Storage
	tools   Tools
	log     *slog.Logger
	quick   *lane
	heavy   *lane
	options func(context.Context) Options
	loc     *time.Location // for countdown boards; nil = the machine's zone
	web     *http.Client   // reads boards' tables and forecasts
	boardMu sync.Mutex     // one board recipe change at a time

	speedMu sync.Mutex
	speed   float64 // seconds a conversion takes per second of video, learnt as they finish
}

// errHeavy says the quick lane has passed the file on to the heavy one.
var errHeavy = errors.New("passed on to the heavy lane")

// Time limits, so a file that makes ffmpeg hang fails instead of holding up
// every upload after it. A conversion gets time in proportion to the video.
var (
	probeTimeout = 2 * time.Minute // a var so tests can shorten it
	imageTimeout = 5 * time.Minute
)

func encodeTimeout(durationMS int64) time.Duration {
	return 15*time.Minute + 10*time.Duration(durationMS)*time.Millisecond
}

func NewWorker(st *store.Store, storage *Storage, tools Tools, log *slog.Logger) *Worker {
	return &Worker{store: st, storage: storage, tools: tools, log: log, quick: newLane(), heavy: newLane(), speed: 1,
		options: func(context.Context) Options { return DefaultOptions() }, web: SafeWebClient()}
}

func (w *Worker) Tools() Tools { return w.tools }

// SetOptions makes the worker read the processing options from f for every
// file, so a change in the settings applies to the next upload.
func (w *Worker) SetOptions(f func(context.Context) Options) { w.options = f }

// Enqueue schedules a media item; it never blocks the caller.
func (w *Worker) Enqueue(id int64) {
	j := job{ID: id}
	if m, err := w.store.Media(context.Background(), id); err == nil {
		j.Client = m.ClientID
	}
	w.quick.push(j)
}

// Run resumes items left "processing" by a previous run, then serves both
// lanes until ctx ends.
func (w *Worker) Run(ctx context.Context) {
	if pending, err := w.store.MediaByStatus(ctx, "processing"); err == nil {
		for _, m := range pending {
			w.quick.push(job{ID: m.ID, Client: m.ClientID})
		}
	}
	go w.serve(ctx, w.heavy, w.processHeavy)
	w.serve(ctx, w.quick, w.process)
}

func (w *Worker) serve(ctx context.Context, l *lane, process func(context.Context, job) error) {
	for {
		j, item, ok := l.next(ctx)
		if !ok {
			select {
			case <-ctx.Done():
				return
			case <-l.wake:
				continue
			}
		}
		err := process(reportTo(item, l), j)
		// A stopped item was deleted: nothing to mark, whatever ffmpeg said.
		if err != nil && !errors.Is(err, errHeavy) && item.Err() == nil && !errors.Is(err, context.Canceled) {
			w.log.Error("Файлът не можа да се обработи", "файл", j.ID, "грешка", err)
			w.store.MarkMediaFailed(context.Background(), j.ID, err.Error())
		}
		l.finish()
	}
}

// Stop ends the processing of item id, waiting or under way, and waits until
// its ffmpeg has let go of the files; the item is about to be deleted. False
// if it is still at work after a while: deleting it then is not safe, as its
// id goes to the next upload and the old work would land on that.
func (w *Worker) Stop(id int64) bool {
	w.quick.remove(id)
	w.heavy.remove(id)
	return w.quick.halt(id) && w.heavy.halt(id)
}

// process is the quick lane: it checks the item, or passes it on to the
// heavy lane when it needs an encode.
func (w *Worker) process(ctx context.Context, j job) error {
	m, err := w.store.Media(ctx, j.ID)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if m.Status != "processing" {
		return nil
	}
	if m.SHA256 == "" && m.Recipe != "" {
		if m.Kind == "image" { // a board: drawn in a moment
			return w.render(ctx, m)
		}
		dur := int64(60_000)
		if sh, err := ParseSlideshow(m.Recipe); err == nil {
			dur = int64(sh.TotalS() * 1000)
		}
		w.heavy.push(job{ID: m.ID, Client: m.ClientID, DurationMS: dur})
		return errHeavy
	}
	if m.SHA256 == "" && m.SourceID.Valid {
		var dur int64
		if src, err := w.store.Media(ctx, m.SourceID.Int64); err == nil {
			dur = src.DurationMS
		}
		w.heavy.push(job{ID: m.ID, Client: m.ClientID, DurationMS: dur})
		return errHeavy
	}
	return w.inspect(ctx, m, true)
}

// processHeavy is the heavy lane: encodes and slideshows.
func (w *Worker) processHeavy(ctx context.Context, j job) error {
	m, err := w.store.Media(ctx, j.ID)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if m.Status != "processing" {
		return nil
	}
	start := time.Now()
	switch {
	case m.SHA256 == "" && m.Recipe != "":
		err = w.render(ctx, m)
	case m.SHA256 == "" && m.SourceID.Valid:
		err = w.convert(ctx, m)
	default:
		err = w.autoConvert(ctx, m)
	}
	if err == nil && m.Kind == "video" && m.Recipe == "" {
		w.learnSpeed(time.Since(start), j.DurationMS)
	}
	return err
}

// inspect probes the item's file and marks it ready. For a fresh upload
// (prepare) it first applies the processing options: images larger than the
// screen are shrunk, videos are converted in place when the settings say so.
func (w *Worker) inspect(ctx context.Context, m *store.Media, prepare bool) error {
	path := w.storage.Path(m.SHA256, m.Ext)
	upload := prepare && !m.SourceID.Valid && m.Recipe == ""
	opts := w.optionsFor(ctx, m)

	switch m.Kind {
	case "image":
		wd, ht, err := ImageSize(path)
		if err != nil {
			return fmt.Errorf(i18n.T("Файлът не е валидно изображение: %v"), err)
		}
		if upload && !opts.fits(wd, ht) && w.tools.FFmpeg != "" {
			old := *m
			if err := w.shrinkImage(ctx, m, opts); err != nil {
				w.log.Warn("Снимката не можа да се смали; остава оригиналът", "снимка", m.Name, "грешка", err)
				return w.inspectWith(ctx, m)
			}
			note := Warning{Level: "info", Code: "resized",
				Message: i18n.Tf("Смалена от %d×%d (%s), за да се побере в екран %d×%d.", wd, ht, formatSize(old.Size), opts.ImageW, opts.ImageH)}
			if err := w.inspectWith(ctx, m, note); err != nil {
				return err
			}
			w.log.Info("Снимката е смалена", "снимка", m.Name, "беше", fmt.Sprintf("%d×%d", wd, ht))
			w.dropUnused(ctx, &old)
			return nil
		}
		return w.inspectWith(ctx, m)
	case "video":
		if upload && opts.VideoAuto != "off" && w.tools.FFmpeg != "" {
			r, err := w.tools.Probe(ctx, path)
			if err != nil {
				break // inspectWith reports it
			}
			plan := ConvertPlan(CheckVideo(m.Ext, r))
			if opts.VideoAuto == "always" {
				plan = "encode"
			}
			if plan == "remux" || plan == "audio" {
				// Quick: the picture is copied as it is.
				err := w.repackage(ctx, m, plan, r.DurationMS)
				if err == nil || ctx.Err() != nil {
					return err
				}
				w.log.Warn("Препакетирането не успя; видеото ще се конвертира", "видео", m.Name, "грешка", err)
				plan = "encode"
			}
			if plan == "encode" {
				w.log.Info("Автоматично конвертиране на видео", "видео", m.Name)
				w.heavy.push(job{ID: m.ID, Client: m.ClientID, DurationMS: r.DurationMS})
				return errHeavy
			}
		}
	}
	return w.inspectWith(ctx, m)
}

// repackage puts the video's picture as it is into MP4, with the sound as it
// is ("remux") or turned into AAC ("audio"): seconds, where an encode takes
// minutes.
func (w *Worker) repackage(ctx context.Context, m *store.Media, plan string, durationMS int64) error {
	tmp, err := w.storage.TempFile("repack-*.mp4")
	if err != nil {
		return err
	}
	out := tmp.Name()
	tmp.Close()
	defer os.Remove(out)
	ctx, cancel := context.WithTimeout(ctx, encodeTimeout(durationMS))
	defer cancel()
	if err := w.ffmpeg(ctx, repackArgs(w.storage.Path(m.SHA256, m.Ext), out, plan == "audio")); err != nil {
		return err
	}
	old := *m
	if err := w.replace(m, out, "mp4"); err != nil {
		return err
	}
	note := Warning{Level: "info", Code: "converted",
		Message: i18n.Tf("Препакетирано в MP4 без прекодиране на картината (оригинал: %s, %s).", strings.ToUpper(old.Ext), formatSize(old.Size))}
	if err := w.inspectWith(ctx, m, note); err != nil {
		return err
	}
	w.dropUnused(ctx, &old)
	return nil
}

// autoConvert re-encodes an upload in place, in the heavy lane.
func (w *Worker) autoConvert(ctx context.Context, m *store.Media) error {
	path := w.storage.Path(m.SHA256, m.Ext)
	r, err := w.tools.Probe(ctx, path)
	if err != nil {
		return err
	}
	out, err := w.encode(ctx, path, r.Height > r.Width, r.DurationMS, w.optionsFor(ctx, m))
	if err != nil {
		return fmt.Errorf(i18n.T("автоматичното конвертиране не успя: %w"), err)
	}
	defer os.Remove(out)
	old := *m
	if err := w.replace(m, out, "mp4"); err != nil {
		return err
	}
	note := Warning{Level: "info", Code: "converted",
		Message: i18n.Tf("Конвертирано автоматично за плейърите (оригинал: %s, %s).", strings.ToUpper(old.Ext), formatSize(old.Size))}
	if err := w.inspectWith(ctx, m, note); err != nil {
		return err
	}
	w.dropUnused(ctx, &old)
	return nil
}

// optionsFor is how m is prepared: the choice made when it was uploaded,
// else the hub settings.
func (w *Worker) optionsFor(ctx context.Context, m *store.Media) Options {
	if m.Prep != "" {
		var p Prep
		if err := json.Unmarshal([]byte(m.Prep), &p); err == nil {
			if o, err := p.Options(); err == nil {
				return o
			}
		}
		w.log.Warn("Невалиден избор за обработка; ползват се настройките на хъба", "файл", m.Name)
	}
	return w.options(ctx)
}

// shrinkImage fits the item's image into the screen box and makes the
// smaller file its content.
func (w *Worker) shrinkImage(ctx context.Context, m *store.Media, opts Options) error {
	dir, err := w.storage.TempDir("image-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	ext := m.Ext
	if ext == "webp" || ext == "jpeg" {
		ext = "jpg" // WebP is not safe on every player
	}
	out := filepath.Join(dir, "out."+ext)
	ctx, cancel := context.WithTimeout(ctx, imageTimeout)
	defer cancel()
	if err := w.ffmpeg(ctx, opts.imageArgs(w.storage.Path(m.SHA256, m.Ext), out)); err != nil {
		return err
	}
	return w.replace(m, out, ext)
}

// replace makes the finished file at out the item's content (in memory; the
// row changes when the item is marked ready).
func (w *Worker) replace(m *store.Media, out, ext string) error {
	sha, size, err := w.storage.Adopt(out, ext)
	if err != nil {
		return err
	}
	m.SHA256, m.Size, m.Ext = sha, size, ext
	return nil
}

// dropUnused removes a replaced blob unless another item still serves it.
func (w *Worker) dropUnused(ctx context.Context, old *store.Media) {
	if used, err := w.store.BlobInUse(ctx, old.SHA256, old.Ext); err == nil && !used {
		w.storage.Remove(old.SHA256, old.Ext)
	}
}

func formatSize(n int64) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%d KB", n>>10)
}

// inspectWith probes the file as it is now and marks the item ready, with
// notes (e.g. "shrunk") in front of the compatibility warnings.
func (w *Worker) inspectWith(ctx context.Context, m *store.Media, notes ...Warning) error {
	path := w.storage.Path(m.SHA256, m.Ext)
	p := store.MediaProbe{SHA256: m.SHA256, Ext: m.Ext, Size: m.Size}
	var warnings []Warning

	switch m.Kind {
	case "image":
		wd, ht, err := ImageSize(path)
		if err != nil {
			return fmt.Errorf(i18n.T("Файлът не е валидно изображение: %v"), err)
		}
		p.Width, p.Height = wd, ht
		warnings = CheckImage(m.Ext, wd, ht)
		p.HasThumb = w.thumb(m.SHA256, func(dst string) error { return ImageThumb(path, dst) })
	case "video", "audio":
		r, err := w.tools.Probe(ctx, path)
		if err != nil {
			if w.tools.FFprobe == "" {
				warnings = append(warnings, Warning{Level: "warn", Code: "noffmpeg",
					Message: i18n.T("ffmpeg не е наличен на сървъра: файлът не е проверен за съвместимост.")})
				break
			}
			return fmt.Errorf(i18n.T("Файлът не може да се прочете: %v"), err)
		}
		p.Width, p.Height, p.DurationMS = r.Width, r.Height, r.DurationMS
		p.VideoCodec, p.AudioCodec, p.FPS, p.Bitrate = r.VideoCodec, r.AudioCodec, r.FPS, r.Bitrate
		if m.Kind == "video" {
			warnings = CheckVideo(m.Ext, r)
			p.HasThumb = w.thumb(m.SHA256, func(dst string) error {
				return w.tools.VideoThumb(ctx, path, dst, r.DurationMS)
			})
		} else {
			warnings = CheckAudio(m.Ext, r)
		}
	}
	warnings = append(append([]Warning{}, notes...), warnings...)
	js, _ := json.Marshal(warnings)
	p.Warnings = string(js)
	err := w.store.MarkMediaReady(ctx, m.ID, p)
	if errors.Is(err, store.ErrNotFound) {
		// Deleted while it was being made: its new file serves nothing.
		w.dropUnused(context.Background(), m)
		return nil
	}
	if err == nil && m.Replaces.Valid {
		// A new version, ready: it takes the old file's place.
		prev, err := w.store.ReplaceMedia(ctx, m.Replaces.Int64, m.ID)
		if errors.Is(err, store.ErrNotFound) {
			return nil // the old file went meanwhile: this one stays a file of its own
		}
		if err != nil {
			return err
		}
		w.dropUnused(context.Background(), prev)
		w.log.Info(i18n.T("Файлът е заменен с нова версия"), "файл", prev.Name)
	}
	return err
}

// thumb creates the thumbnail unless an identical blob already has one.
func (w *Worker) thumb(sha string, create func(dst string) error) bool {
	dst := w.storage.ThumbPath(sha)
	if _, err := os.Stat(dst); err == nil {
		return true
	}
	if err := create(dst); err != nil {
		w.log.Warn("Миниатюрата не се създаде", "sha", sha[:12], "грешка", err)
		return false
	}
	return true
}

// convert re-encodes the source video to H.264/AAC MP4 within 1080p30, the
// format every Android 7 player handles, then inspects the result.
func (w *Worker) convert(ctx context.Context, m *store.Media) error {
	if w.tools.FFmpeg == "" {
		return errors.New(i18n.T("ffmpeg не е наличен на сървъра"))
	}
	src, err := w.store.Media(ctx, m.SourceID.Int64)
	if err != nil {
		return fmt.Errorf(i18n.T("изходният файл липсва: %w"), err)
	}
	w.log.Info("Конвертиране на видео", "видео", src.Name, "резултат", m.Name)
	out, err := w.encode(ctx, w.storage.Path(src.SHA256, src.Ext), src.Height > src.Width, src.DurationMS, w.optionsFor(ctx, src))
	if err != nil {
		return fmt.Errorf(i18n.T("конвертирането не успя: %w"), err)
	}
	defer os.Remove(out)
	return w.adopt(ctx, m, out)
}

// encode converts a video for the players into a temporary MP4 (see
// Options.videoArgs); the caller removes or adopts it.
func (w *Worker) encode(ctx context.Context, in string, portrait bool, durationMS int64, opts Options) (string, error) {
	tmp, err := w.storage.TempFile("convert-*.mp4")
	if err != nil {
		return "", err
	}
	out := tmp.Name()
	tmp.Close()
	limit := encodeTimeout(durationMS)
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	args := append([]string{"-progress", "pipe:1", "-nostats"}, opts.videoArgs(in, out, portrait)...)
	if err := w.ffmpegProgress(ctx, args, durationMS); err != nil {
		os.Remove(out)
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", fmt.Errorf(i18n.T("ffmpeg не завърши за %d мин; файлът може да е повреден"), int(limit.Minutes()))
		}
		return "", err
	}
	return out, nil
}

// render turns the item's recipe into its file: a slideshow into an MP4,
// a board into a PNG.
func (w *Worker) render(ctx context.Context, m *store.Media) error {
	if w.tools.FFmpeg == "" {
		return errors.New(i18n.T("ffmpeg не е наличен на сървъра"))
	}
	if m.Kind == "image" {
		return w.renderBoard(ctx, m)
	}
	sh, err := ParseSlideshow(m.Recipe)
	if err == nil {
		err = sh.Normalize()
	}
	if err != nil {
		return fmt.Errorf(i18n.T("невалидна рецепта: %v"), err)
	}
	file := func(id int64, kind string) (string, error) {
		src, err := w.store.Media(ctx, id)
		if err != nil || src.Kind != kind || src.Status != "ready" {
			return "", fmt.Errorf(i18n.T("файл #%d липсва или още не е готов"), id)
		}
		// ffmpeg runs in the job directory, so relative paths would break.
		return filepath.Abs(w.storage.Path(src.SHA256, src.Ext))
	}
	images := make([]string, len(sh.Items))
	for i, it := range sh.Items {
		if images[i], err = file(it.MediaID, "image"); err != nil {
			return err
		}
	}
	audio := ""
	if sh.AudioID != 0 {
		if audio, err = file(sh.AudioID, "audio"); err != nil {
			return err
		}
	}
	logo := ""
	if sh.Logo != nil {
		if logo, err = file(sh.Logo.MediaID, "image"); err != nil {
			return err
		}
	}

	dir, err := w.storage.TempDir("render-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "out.mp4")
	qr := ""
	if sh.QR != nil {
		qr = filepath.Join(dir, "qr.png")
		if err := WriteQR(sh.QR.Text, qr, sh.QRPixels()); err != nil {
			return err
		}
	}
	job := sh.Job(images, audio, logo, qr, out)
	for name, content := range job.Files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			return err
		}
	}
	if sh.HasText() {
		font, err := FindFont(Fonts[sh.Text.Font])
		if err != nil {
			return err
		}
		if err := copyFile(font, filepath.Join(dir, SlideshowFont)); err != nil {
			return err
		}
	}
	w.log.Info("Правене на видео от снимки", "видео", m.Name, "снимки", len(images), "секунди", sh.TotalS())
	cmd := command(ctx, w.tools.FFmpeg, job.Args...)
	cmd.Dir = dir
	if err := run(cmd); err != nil {
		return fmt.Errorf(i18n.T("видеото не можа да се направи: %w"), err)
	}
	if n := sh.Loops(); n > 0 {
		// Repeat by copying the encoded stream: no quality loss, takes seconds.
		looped := filepath.Join(dir, "looped.mp4")
		if err := w.ffmpeg(ctx, []string{"-v", "error", "-y", "-stream_loop", strconv.Itoa(n), "-i", out,
			"-map", "0", "-c", "copy", "-movflags", "+faststart", looped}); err != nil {
			return fmt.Errorf(i18n.T("повторението на видеото не успя: %w"), err)
		}
		out = looped
	}
	return w.adopt(ctx, m, out)
}

// renderBoard draws the item's board recipe into a PNG and makes it the
// item's content.
func (w *Worker) renderBoard(ctx context.Context, m *store.Media) error {
	b, err := ParseBoard(m.Recipe)
	if err == nil {
		err = b.Normalize()
	}
	if err != nil {
		return fmt.Errorf(i18n.T("невалидна рецепта: %v"), err)
	}
	image := ""
	if b.ImageID != 0 {
		src, err := w.store.Media(ctx, b.ImageID)
		if err != nil || src.Kind != "image" || src.Status != "ready" {
			return fmt.Errorf(i18n.T("файл #%d липсва или още не е готов"), b.ImageID)
		}
		if image, err = filepath.Abs(w.storage.Path(src.SHA256, src.Ext)); err != nil {
			return err
		}
	}
	font, err := FindFont(Fonts[b.Font])
	if err != nil {
		return err
	}
	dir, err := w.storage.TempDir("board-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "out.png")
	qr := ""
	if b.QR != "" {
		qr = filepath.Join(dir, "qr.png")
		if err := WriteQR(b.QR, qr, b.QRPixels()); err != nil {
			return err
		}
	}
	job := b.Resolved(time.Now().In(w.location())).Job(image, qr, out)
	for name, content := range job.Files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			return err
		}
	}
	if err := copyFile(font, filepath.Join(dir, SlideshowFont)); err != nil {
		return err
	}
	cmd := command(ctx, w.tools.FFmpeg, job.Args...)
	cmd.Dir = dir
	if err := run(cmd); err != nil {
		return fmt.Errorf(i18n.T("таблото не можа да се направи: %w"), err)
	}
	if err := w.replace(m, out, "png"); err != nil {
		return err
	}
	return w.inspectWith(ctx, m)
}

// RenderNow renders a new item's recipe at once instead of in the queue,
// for content that must be ready before the request returns.
func (w *Worker) RenderNow(ctx context.Context, id int64) error {
	m, err := w.store.Media(ctx, id)
	if err != nil {
		return err
	}
	if err := w.render(ctx, m); err != nil {
		w.store.MarkMediaFailed(context.Background(), id, err.Error())
		return err
	}
	return nil
}

// RerenderBoard draws a board again after its recipe changed, in place: the
// item keeps its id, so every campaign showing it gets the new picture.
func (w *Worker) RerenderBoard(ctx context.Context, id int64) error {
	w.boardMu.Lock()
	defer w.boardMu.Unlock()
	return w.rerenderBoard(ctx, id)
}

func (w *Worker) rerenderBoard(ctx context.Context, id int64) error {
	if w.tools.FFmpeg == "" {
		return errors.New(i18n.T("ffmpeg не е наличен на сървъра"))
	}
	m, err := w.store.Media(ctx, id)
	if err != nil {
		return err
	}
	old := *m
	if err := w.renderBoard(ctx, m); err != nil {
		return err
	}
	if old.SHA256 != m.SHA256 {
		w.dropUnused(ctx, &old)
		w.log.Info("Таблото е обновено", "табло", m.Name)
	}
	return nil
}

// EditBoard gives a board a new recipe and draws it again in place; when
// drawing fails the old recipe stays.
func (w *Worker) EditBoard(ctx context.Context, id int64, recipe string) error {
	w.boardMu.Lock()
	defer w.boardMu.Unlock()
	m, err := w.store.Media(ctx, id)
	if err != nil {
		return err
	}
	if err := w.store.SetMediaRecipe(ctx, id, recipe); err != nil {
		return err
	}
	if err := w.rerenderBoard(ctx, id); err != nil {
		w.store.SetMediaRecipe(context.Background(), id, m.Recipe)
		return err
	}
	return nil
}

// SetWebClient replaces the client that reads boards' tables and forecasts
// (tests read from the local machine, which the default client refuses).
func (w *Worker) SetWebClient(c *http.Client) { w.web = c }

// FetchForecast reads the forecast a weather board shows.
func (w *Worker) FetchForecast(ctx context.Context, wb BoardWeather) (Forecast, error) {
	return FetchForecast(ctx, w.web, wb, w.location())
}

// SearchPlaces finds places for a weather board.
func (w *Worker) SearchPlaces(ctx context.Context, query, lang string) ([]Place, error) {
	return SearchPlaces(ctx, w.web, query, lang)
}

// FetchSheet reads a board's rows from the table at link.
func (w *Worker) FetchSheet(ctx context.Context, link string, header bool) ([]BoardRow, error) {
	return FetchSheet(ctx, w.web, link, header)
}

// RefreshSheets reads the tables of every board that takes its rows from
// one and draws again the boards whose rows changed. A table that cannot be
// read leaves its boards as they were and notes why on them.
func (w *Worker) RefreshSheets(ctx context.Context) {
	boards, err := w.store.MediaWithRecipe(ctx, "image", `%"sheet":%`)
	if err != nil {
		w.log.Warn("Таблата с таблици не се заредиха", "грешка", err)
		return
	}
	type read struct {
		rows []BoardRow
		err  error
	}
	cache := map[string]read{} // one read per table per round
	for _, m := range boards {
		if ctx.Err() != nil {
			return
		}
		b, err := ParseBoard(m.Recipe)
		if err != nil || b.Sheet == "" || m.Status != "ready" {
			continue
		}
		key := fmt.Sprint(b.SheetHeader, " ", b.Sheet)
		r, ok := cache[key]
		if !ok {
			r.rows, r.err = w.FetchSheet(ctx, b.Sheet, b.SheetHeader)
			cache[key] = r
		}
		err = w.applyLive(ctx, m.ID, func(cur Board) bool {
			return cur.Sheet == b.Sheet && cur.SheetHeader == b.SheetHeader
		}, func(cur *Board) (string, bool) {
			if r.err != nil {
				return r.err.Error(), false
			}
			if slices.Equal(cur.Rows, r.rows) {
				return "", false
			}
			cur.Rows = r.rows
			return "", true
		}, func(b *Board) *string { return &b.SheetError })
		if err != nil {
			w.log.Warn("Таблото не се обнови от таблицата", "табло", m.Name, "грешка", err)
		}
	}
}

// RefreshWeather reads the forecasts of the weather boards and draws again
// the boards whose forecast changed; a failed read leaves the board as it
// was and notes why on it.
func (w *Worker) RefreshWeather(ctx context.Context) {
	boards, err := w.store.MediaWithRecipe(ctx, "image", `%"weather":{%`)
	if err != nil {
		w.log.Warn("Таблата с прогноза не се заредиха", "грешка", err)
		return
	}
	type read struct {
		f   Forecast
		err error
	}
	cache := map[string]read{}
	for _, m := range boards {
		if ctx.Err() != nil {
			return
		}
		b, err := ParseBoard(m.Recipe)
		if err != nil || b.Weather == nil || m.Status != "ready" {
			continue
		}
		key := fmt.Sprint(b.Weather.Lat, b.Weather.Lon)
		r, ok := cache[key]
		if !ok {
			r.f, r.err = w.FetchForecast(ctx, *b.Weather)
			cache[key] = r
		}
		err = w.applyLive(ctx, m.ID, func(cur Board) bool {
			return cur.Weather != nil && cur.Weather.Lat == b.Weather.Lat && cur.Weather.Lon == b.Weather.Lon
		}, func(cur *Board) (string, bool) {
			if r.err != nil {
				return r.err.Error(), false
			}
			was := cur.JSON()
			r.f.Apply(cur)
			return "", cur.JSON() != was
		}, func(b *Board) *string { return &b.WeatherError })
		if err != nil {
			w.log.Warn("Таблото с прогноза не се обнови", "табло", m.Name, "грешка", err)
		}
	}
}

// applyLive changes a board from what was read for it, unless it was edited
// meanwhile (same reports it still takes the same source): update returns
// the note to keep on the board and whether its texts changed, note points
// at where the note goes.
func (w *Worker) applyLive(ctx context.Context, id int64, same func(Board) bool, update func(*Board) (string, bool), note func(*Board) *string) error {
	w.boardMu.Lock()
	defer w.boardMu.Unlock()
	m, err := w.store.Media(ctx, id)
	if err != nil {
		return err
	}
	b, err := ParseBoard(m.Recipe)
	if err != nil || !same(b) || m.Status != "ready" {
		return nil
	}
	before, orig := *note(&b), b
	msg, changed := update(&b)
	if changed {
		// Rows the board cannot show leave it as it was, with the reason.
		if err := b.Normalize(); err != nil {
			b, msg, changed = orig, err.Error(), false
		}
	}
	*note(&b) = msg
	if !changed {
		if msg == before {
			return nil
		}
		return w.store.SetMediaRecipe(ctx, id, b.JSON())
	}
	if err := w.store.SetMediaRecipe(ctx, id, b.JSON()); err != nil {
		return err
	}
	if err := w.rerenderBoard(ctx, id); err != nil {
		w.store.SetMediaRecipe(context.Background(), id, m.Recipe)
		return err
	}
	return nil
}

// RunWeather refreshes the weather boards every WeatherEvery until ctx ends.
func (w *Worker) RunWeather(ctx context.Context) {
	for {
		w.RefreshWeather(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(WeatherEvery):
		}
	}
}

// RunSheets refreshes the boards' tables every SheetEvery until ctx ends.
func (w *Worker) RunSheets(ctx context.Context) {
	for {
		w.RefreshSheets(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(SheetEvery):
		}
	}
}

// SetLocation sets the time zone countdown boards count the days in.
func (w *Worker) SetLocation(loc *time.Location) { w.loc = loc }

func (w *Worker) location() *time.Location {
	if w.loc == nil {
		return time.Local
	}
	return w.loc
}

// RefreshCountdowns draws every countdown board again for today; a board
// whose text did not change keeps its file.
func (w *Worker) RefreshCountdowns(ctx context.Context) {
	boards, err := w.store.MediaWithRecipe(ctx, "image", `%"count_to":%`)
	if err != nil {
		w.log.Warn("Таблата с отброяване не се заредиха", "грешка", err)
		return
	}
	for _, m := range boards {
		if m.Status != "ready" {
			continue
		}
		if err := w.RerenderBoard(ctx, m.ID); err != nil {
			w.log.Warn("Таблото с отброяване не се обнови", "табло", m.Name, "грешка", err)
		}
	}
}

// RunCountdowns refreshes the countdown boards at start and just after
// every local midnight until ctx ends.
func (w *Worker) RunCountdowns(ctx context.Context) {
	for {
		w.RefreshCountdowns(ctx)
		now := time.Now().In(w.location())
		next := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 1, 0, 0, now.Location())
		select {
		case <-ctx.Done():
			return
		case <-time.After(next.Sub(now)):
		}
	}
}

func (w *Worker) ffmpeg(ctx context.Context, args []string) error {
	return run(command(ctx, w.tools.FFmpeg, args...))
}

// ffmpegProgress runs an ffmpeg that writes -progress to stdout and turns
// out_time against the video's length into the item's share done.
func (w *Worker) ffmpegProgress(ctx context.Context, args []string, durationMS int64) error {
	cmd := command(ctx, w.tools.FFmpeg, args...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		v, ok := strings.CutPrefix(sc.Text(), "out_time_us=")
		if us, err := strconv.ParseInt(v, 10, 64); ok && err == nil && durationMS > 0 {
			report(ctx, min(max(float64(us)/1000/float64(durationMS), 0), 0.99))
		}
	}
	if err := cmd.Wait(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 500 {
			msg = msg[len(msg)-500:]
		}
		return fmt.Errorf("%v: %s", err, msg)
	}
	return nil
}

// run executes cmd and folds the tail of its output into the error.
func run(cmd *exec.Cmd) error {
	outp, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(outp))
		if len(msg) > 500 {
			msg = msg[len(msg)-500:]
		}
		return fmt.Errorf("%v: %s", err, msg)
	}
	return nil
}

// adopt stores a freshly encoded MP4 as the item's content and inspects it.
func (w *Worker) adopt(ctx context.Context, m *store.Media, out string) error {
	if err := w.replace(m, out, "mp4"); err != nil {
		return err
	}
	return w.inspectWith(ctx, m)
}

// FindFont locates a caption font: tools/fonts next to the exe first, so a
// server without the Windows fonts can be given them, then the system fonts.
func FindFont(file string) (string, error) {
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Join(filepath.Dir(exe), "tools", "fonts"))
	}
	if win := os.Getenv("WINDIR"); win != "" {
		dirs = append(dirs, filepath.Join(win, "Fonts"))
	}
	dirs = append(dirs, "/usr/share/fonts/truetype/msttcorefonts")
	for _, d := range dirs {
		p := filepath.Join(d, file)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf(i18n.T("шрифтът %s не е намерен (сложете го в tools\\fonts)"), file)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
