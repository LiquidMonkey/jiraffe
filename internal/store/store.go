// Package store keeps jiraffe's local memory of boards in one JSON file:
// recent boards and, per issue, the last seen updated time and snapshot.
// Nothing here is sent to Jira (ADR 0004).
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// Boards not opened, and issues neither updated nor loaded, for KeepFor are
// dropped on every save, so the file stays small without a cleanup command.
const KeepFor = 90 * 24 * time.Hour

type Board struct {
	Name string `json:"name"`
	// False when only tracked for change markers (recent_boards: false).
	Recent     bool      `json:"recent,omitempty"`
	LastOpened time.Time `json:"last_opened"`
	// Nil when never changed.
	View *View `json:"view,omitempty"`
	// Issue key to Jira updated time last seen. An issue without an entry is
	// new: recorded as seen, so only changes after a first look count, but
	// see Snapshot.New.
	Seen map[string]time.Time `json:"seen,omitempty"`
	// When each issue was last on the loaded board, read or not: keeps the
	// entry of a quiet issue that is still there (ADR 0024).
	Loaded map[string]time.Time `json:"loaded,omitempty"`
	// Sprint id (0: the whole board) to when its issues were last loaded.
	Looks map[int]time.Time `json:"looks,omitempty"`
	// Pruned with Seen (ADR 0011).
	Snaps map[string]domain.Snapshot `json:"snapshots,omitempty"`
}

// Filters are not kept: restored silently they would hide issues without the
// user noticing.
type View struct {
	GroupBy string `json:"group_by"`
	Mode    string `json:"mode,omitempty"`
	// All is how files from before Mode said "all": read, never written.
	All bool `json:"all,omitempty"`
}

type State struct {
	Boards map[string]*Board `json:"boards"`
	// By issue key, not per board: an answer counts on every board that shows
	// the issue (ADR 0022).
	Handled map[string]Handled `json:"handled,omitempty"`
}

type Handled struct {
	// When the comment I handled was written.
	Comment time.Time `json:"comment"`
	Marked  time.Time `json:"marked"`
}

// Longer than KeepFor: a dropped mark brings the ! back on an issue nobody touched.
const keepHandledFor = 365 * 24 * time.Hour

type Store struct {
	path string
	now  func() time.Time
}

func Path(getenv func(string) string) string {
	base := getenv("XDG_STATE_HOME")
	if base == "" {
		base = filepath.Join(getenv("HOME"), ".local", "state")
	}
	return filepath.Join(base, "jiraffe", "state.json")
}

// The file is created on the first write.
func New(path string) *Store {
	return &Store{path: path, now: time.Now}
}

// A missing file is an empty state. A broken file is too, with an error: it
// is a cache, so the next write replaces it.
func (s *Store) Load() (State, error) {
	st := State{Boards: map[string]*Board{}}
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, fmt.Errorf("read %s: %w", s.path, err)
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		return State{Boards: map[string]*Board{}}, fmt.Errorf("%s is broken, starting fresh: %w", s.path, err)
	}
	if st.Boards == nil {
		st.Boards = map[string]*Board{}
	}
	for id, b := range st.Boards {
		if b == nil {
			delete(st.Boards, id)
		}
	}
	return st, nil
}

// Re-reads the file first, so another jiraffe window's boards are kept. fn
// gets a new, empty entry when the board is unknown.
func (s *Store) Update(boardID int, fn func(*Board)) error {
	return s.updateState(func(st *State) {
		id := strconv.Itoa(boardID)
		b := st.Boards[id]
		if b == nil {
			b = &Board{}
			st.Boards[id] = b
		}
		fn(b)
	})
}

// Issue key to the time of the comment I marked handled.
func (s *Store) Handled() (map[string]time.Time, error) {
	st, err := s.Load()
	out := make(map[string]time.Time, len(st.Handled))
	for key, h := range st.Handled {
		out[key] = h.Comment
	}
	return out, err
}

// A zero comment time removes the mark.
func (s *Store) SetHandled(issueKey string, comment time.Time) error {
	return s.updateState(func(st *State) {
		if comment.IsZero() {
			delete(st.Handled, issueKey)
			return
		}
		if st.Handled == nil {
			st.Handled = map[string]Handled{}
		}
		st.Handled[issueKey] = Handled{Comment: comment, Marked: s.now()}
	})
}

func (s *Store) updateState(fn func(*State)) error {
	st, loadErr := s.Load()
	fn(&st)
	s.prune(&st)
	if err := s.write(st); err != nil {
		return err
	}
	// A broken file was replaced; still say so once.
	return loadErr
}

type RecentBoard struct {
	ID         int
	Name       string
	LastOpened time.Time
}

// Last opened first.
func (s *Store) Recent() ([]RecentBoard, error) {
	st, err := s.Load()
	var out []RecentBoard
	for id, b := range st.Boards {
		n, convErr := strconv.Atoi(id)
		if convErr != nil || n <= 0 || !b.Recent || b.LastOpened.Before(s.now().Add(-KeepFor)) {
			continue
		}
		out = append(out, RecentBoard{ID: n, Name: b.Name, LastOpened: b.LastOpened})
	}
	slices.SortFunc(out, func(a, b RecentBoard) int {
		if c := b.LastOpened.Compare(a.LastOpened); c != 0 {
			return c
		}
		return a.ID - b.ID
	})
	return out, err
}

func (s *Store) Forget(boardID int) error {
	st, _ := s.Load()
	delete(st.Boards, strconv.Itoa(boardID))
	s.prune(&st)
	return s.write(st)
}

func (s *Store) prune(st *State) {
	for key, h := range st.Handled {
		if h.Marked.Before(s.now().Add(-keepHandledFor)) {
			delete(st.Handled, key)
		}
	}
	cutoff := s.now().Add(-KeepFor)
	for id, b := range st.Boards {
		if b.LastOpened.Before(cutoff) {
			delete(st.Boards, id)
			continue
		}
		// A dropped issue that shows up again is new to jiraffe, so it is
		// recorded again without a marker.
		maps.DeleteFunc(b.Seen, func(key string, t time.Time) bool {
			return t.Before(cutoff) && b.Loaded[key].Before(cutoff)
		})
		maps.DeleteFunc(b.Loaded, func(key string, _ time.Time) bool { return !hasSeen(b, key) })
		maps.DeleteFunc(b.Snaps, func(key string, _ domain.Snapshot) bool { return !hasSeen(b, key) })
		maps.DeleteFunc(b.Looks, func(_ int, t time.Time) bool { return t.Before(cutoff) })
	}
}

// Temp file plus rename, so a crash never leaves half a file.
func (s *Store) write(st State) error {
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".state-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// CreateTemp makes the file 0600 already: only the user can read it.
	return os.Rename(tmp.Name(), s.path)
}
