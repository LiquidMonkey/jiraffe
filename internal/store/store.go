// Package store keeps jiraffe's local memory of boards in one JSON file:
// which boards were opened (for the recent list) and, per issue, the
// updated time and a snapshot last seen (for "changed since last look"). Nothing here is
// sent to Jira. See docs/adr/0004-local-board-history.md.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// KeepFor is how long an entry survives without activity: boards not
// opened and issues not updated for this long are dropped on every save,
// so the file stays small without a cleanup command.
const KeepFor = 90 * 24 * time.Hour

// Board is what is remembered about one board.
type Board struct {
	Name string `json:"name"`
	// Recent lists the board on the start screen; false when it is only
	// tracked for change markers (recent_boards: false).
	Recent     bool      `json:"recent,omitempty"`
	LastOpened time.Time `json:"last_opened"`
	// View is how the board was last shown; nil when never changed.
	View *View `json:"view,omitempty"`
	// Seen holds, per issue key, the Jira updated time the user last saw.
	// An issue without an entry is new to jiraffe: it is recorded as seen,
	// never marked, so only changes after a first look count.
	Seen map[string]time.Time `json:"seen,omitempty"`
	// Snaps holds, per issue key, the issue as last seen, to tell what
	// changed (docs/adr/0011-what-changed-snapshots.md). It is pruned with
	// Seen.
	Snaps map[string]domain.Snapshot `json:"snapshots,omitempty"`
}

// View is a board's last layout: the grouping (by name, e.g. "assignee")
// and the view (all, open or digest). Filters are not kept: restored
// silently they would hide issues without the user noticing.
type View struct {
	GroupBy string `json:"group_by"`
	Mode    string `json:"mode,omitempty"`
	// All is how files from before Mode said "all": read, never written.
	All bool `json:"all,omitempty"`
}

// State is the whole file: boards by id.
type State struct {
	Boards map[string]*Board `json:"boards"`
}

// Store reads and writes the state file.
type Store struct {
	path string
	now  func() time.Time
}

// Path returns the state file path: $XDG_STATE_HOME/jiraffe/state.json,
// else ~/.local/state/jiraffe/state.json.
func Path(getenv func(string) string) string {
	base := getenv("XDG_STATE_HOME")
	if base == "" {
		base = filepath.Join(getenv("HOME"), ".local", "state")
	}
	return filepath.Join(base, "jiraffe", "state.json")
}

// New returns a store for the file at path; the file is created on the
// first write.
func New(path string) *Store {
	return &Store{path: path, now: time.Now}
}

// Load reads the state. A missing file is an empty state. A broken file is
// also an empty state, with an error saying so: it is a cache, so the next
// write replaces it.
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

// Update changes one board's entry and saves. It reads the file again
// first, so another jiraffe window's boards are kept. fn gets the entry,
// new and empty when the board is unknown.
func (s *Store) Update(boardID int, fn func(*Board)) error {
	st, loadErr := s.Load()
	id := strconv.Itoa(boardID)
	b := st.Boards[id]
	if b == nil {
		b = &Board{}
		st.Boards[id] = b
	}
	fn(b)
	s.prune(&st)
	if err := s.write(st); err != nil {
		return err
	}
	// A broken file was replaced; still say so once.
	return loadErr
}

// RecentBoard is a board in the recent list.
type RecentBoard struct {
	ID         int
	Name       string
	LastOpened time.Time
}

// Recent lists the boards marked recent, last opened first.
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

// Forget removes a board and everything remembered about it.
func (s *Store) Forget(boardID int) error {
	st, _ := s.Load()
	delete(st.Boards, strconv.Itoa(boardID))
	s.prune(&st)
	return s.write(st)
}

// prune drops boards not opened and issues not updated within KeepFor.
func (s *Store) prune(st *State) {
	cutoff := s.now().Add(-KeepFor)
	for id, b := range st.Boards {
		if b.LastOpened.Before(cutoff) {
			delete(st.Boards, id)
			continue
		}
		// A dropped issue that shows up again is new to jiraffe, so it is
		// recorded again without a marker.
		for key, t := range b.Seen {
			if t.Before(cutoff) {
				delete(b.Seen, key)
			}
		}
		for key := range b.Snaps {
			if _, ok := b.Seen[key]; !ok {
				delete(b.Snaps, key)
			}
		}
	}
}

// write saves the state atomically: a temp file in the same directory,
// then a rename, so a crash never leaves half a file.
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
