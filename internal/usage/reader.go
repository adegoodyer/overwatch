package usage

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/adegoodyer/overwatch/internal/board"
	"github.com/adegoodyer/overwatch/internal/statefile"
)

const (
	every    = 5 * time.Second // the collector writes every 15 minutes at most
	maxFiles = 60
	maxSize  = 16 << 20
	// recent is how far back finished steps are looked for: as far as the collector's files go.
	recent = 35 * day
)

// Boards is where the projects and their finished steps come from.
type Boards interface {
	Current() *board.Board
	Events() []board.Event
}

// Usage is what there is to show.
type Usage struct {
	Weeks  []Week  // the newest first
	Failed *Failed // why the newest reading is missing; nil when it isn't
	Found  bool    // the collector's folder can be read
}

// Failed is the collector's last try, when it got no percentage.
type Failed struct {
	At  time.Time `json:"at"`
	Why string    `json:"why"`
}

type rawReading struct {
	At     time.Time  `json:"at"`
	Week   *float64   `json:"week"`
	Resets *time.Time `json:"week_resets"`
}

type rawRow struct {
	Hour     string   `json:"hour"`
	Session  string   `json:"session"`
	Folder   string   `json:"folder"`
	Touched  []string `json:"touched"` // the oldest first
	Model    string   `json:"model"`
	Effort   string   `json:"effort"`
	Agent    bool     `json:"agent"`
	Private  bool     `json:"private"`
	Requests int      `json:"requests"`
	Input    int64    `json:"input"`
	Write5m  int64    `json:"write_5m"`
	Write1h  int64    `json:"write_1h"`
	Read     int64    `json:"read"`
	Output   int64    `json:"output"`
}

type rawChat struct {
	Name    string `json:"name"`
	Private bool   `json:"private"`
	Context int64  `json:"context"`
}

// stamp tells whether a file changed.
type stamp struct{ modified, size int64 }

// file is a day's rows, kept so that only a file that changed is read again.
type file struct {
	stamp
	rows []row
}

// saved is what outlives a restart and the collector's files.
type saved struct {
	Weeks []Week `json:"weeks"`
	Steps []Step `json:"steps"`
	// Folders are the projects that folders were found to be in, for when a worktree is gone.
	Folders map[string]string `json:"folders"`
}

// Reader keeps the usage up to date.
type Reader struct {
	dir     string
	boards  Boards
	log     *slog.Logger
	changed func()
	now     func() time.Time

	mu  sync.Mutex
	cur Usage

	// used by look alone
	looking sync.Mutex
	kept    saved
	path    string
	files   map[string]file
	seen    map[string]stamp
	board   *board.Board
	hour    time.Time
	bad     bool // the folder couldn't be read, and the log says so already
}

// New makes a reader of the collector's folder. changed is called whenever a look finds something new.
func New(dir string, boards Boards, log *slog.Logger, changed func()) *Reader {
	return &Reader{dir: dir, boards: boards, log: log, changed: changed, now: time.Now, files: map[string]file{}}
}

// Remember reads what was saved at path and saves it there from now on. Call it before Run.
func (r *Reader) Remember(path string) error {
	r.looking.Lock()
	defer r.looking.Unlock()
	var k saved
	err := statefile.Load(path, &k)
	r.path, r.kept = path, k
	r.mu.Lock()
	r.cur.Weeks = k.Weeks
	r.mu.Unlock()
	return err
}

// Current is the usage as last worked out. Its slices are never changed afterwards.
func (r *Reader) Current() Usage {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cur
}

// Run looks for changes until ctx ends.
func (r *Reader) Run(ctx context.Context) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if r.look() {
			r.changed()
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// look works everything out again when a file, the board or the hour changed, and says whether the result did.
func (r *Reader) look() bool {
	r.looking.Lock()
	defer r.looking.Unlock()
	now, b := r.now(), r.boards.Current()
	seen, err := r.stat()
	if err != nil {
		if !r.bad {
			r.log.Warn("the usage can't be read - is OVERWATCH_USAGE_DIR mounted?")
		}
		r.bad = true
		return r.show(Usage{Weeks: r.kept.Weeks})
	}
	if !r.bad && r.seen != nil && b == r.board && maps.Equal(seen, r.seen) && now.Truncate(time.Hour).Equal(r.hour) {
		return false
	}

	var readings struct {
		Readings []rawReading `json:"readings"`
		Failed   *Failed      `json:"failed"`
	}
	var chats struct {
		Chats map[string]rawChat `json:"chats"`
	}
	// a file that can't be read leaves everything as it is until the next look
	if err := errors.Join(load(filepath.Join(r.dir, "readings.json"), &readings), load(filepath.Join(r.dir, "chats.json"), &chats)); err != nil {
		return r.unreadable(err)
	}
	folders := maps.Clone(r.kept.Folders)
	if folders == nil {
		folders = map[string]string{}
	}
	rows, err := r.rows(b, seen, folders)
	if err != nil {
		return r.unreadable(err)
	}
	r.bad, r.seen, r.board, r.hour = false, seen, b, now.Truncate(time.Hour)

	next := saved{Folders: folders, Steps: finished(r.kept.Steps, b, r.boards.Events(), now)}
	steps := map[string][]Step{}
	for _, s := range next.Steps {
		steps[s.Project] = append(steps[s.Project], s)
	}
	fresh := weeks(readings.Readings)
	for i := range fresh {
		fresh[i].recall(r.kept.Weeks)
		fresh[i].work(rows, steps, chats.Chats, now)
	}
	next.Weeks = merge(r.kept.Weeks, fresh, now)
	if r.path != "" && !reflect.DeepEqual(next, r.kept) {
		if err := statefile.Save(r.path, next); err != nil {
			r.log.Error("the usage couldn't be saved", "error", err.Error())
		}
	}
	r.kept = next
	return r.show(Usage{Weeks: next.Weeks, Failed: readings.Failed, Found: true})
}

func (r *Reader) unreadable(err error) bool {
	if !r.bad {
		r.log.Warn("a file of the usage can't be read", "error", err.Error())
	}
	r.bad = true
	return false
}

func (r *Reader) show(u Usage) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if reflect.DeepEqual(u, r.cur) {
		return false
	}
	r.cur = u
	return true
}

// stat finds the collector's files.
func (r *Reader) stat() (map[string]stamp, error) {
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		return nil, err
	}
	out := map[string]stamp{}
	for _, e := range slices.Backward(entries) { // the newest days first, should there ever be too many
		if len(out) == maxFiles || !e.Type().IsRegular() || filepath.Ext(e.Name()) != ".json" || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if i, err := e.Info(); err == nil {
			out[e.Name()] = stamp{i.ModTime().UnixNano(), i.Size()}
		}
	}
	return out, nil
}

// load reads one of the collector's files into v; a missing one leaves v alone.
func load(path string, v any) error {
	f, err := os.Open(path) //nolint:gosec // a file in the directory the settings name
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil {
		return err
	}
	if len(b) > maxSize {
		return errors.New(filepath.Base(path) + " is too large")
	}
	return json.Unmarshal(b, v)
}
