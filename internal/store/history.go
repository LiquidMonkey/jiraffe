package store

import (
	"strconv"
	"time"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// History is one board's memory, as the UI uses it. recent and track are
// the recent_boards and track_changes settings.
type History struct {
	store         *Store
	boardID       int
	recent, track bool
}

// NewHistory returns the history of one board.
func NewHistory(s *Store, boardID int, recent, track bool) *History {
	return &History{store: s, boardID: boardID, recent: recent, track: track}
}

// Tracking reports whether change markers are on.
func (h *History) Tracking() bool { return h.track }

// Opened records the board under its name for the recent list. It does
// nothing when recent_boards is off.
func (h *History) Opened(name string) error {
	if !h.recent {
		return nil
	}
	_, err := h.store.Update(h.boardID, func(b *Board) {
		b.Name = name
		b.Recent = true
		b.LastOpened = h.store.now()
	})
	return err
}

// LastView returns the board's last grouping and digest/all view; ok is
// false when none is remembered or recent_boards is off.
func (h *History) LastView() (groupBy string, all bool, ok bool) {
	if !h.recent {
		return "", false, false
	}
	st, _ := h.store.Load()
	b := st.Boards[strconv.Itoa(h.boardID)]
	if b == nil || b.View == nil {
		return "", false, false
	}
	return b.View.GroupBy, b.View.All, true
}

// SaveView remembers the board's grouping and digest/all view. It does
// nothing when recent_boards is off.
func (h *History) SaveView(groupBy string, all bool) error {
	if !h.recent {
		return nil
	}
	_, err := h.store.Update(h.boardID, func(b *Board) {
		b.LastOpened = h.store.now() // else pruning drops a fresh entry
		b.View = &View{GroupBy: groupBy, All: all}
	})
	return err
}

// Changed returns the keys of the issues Jira updated after the user last
// saw them. Issues new to jiraffe are recorded as seen and not returned.
// It returns nil when tracking is off.
func (h *History) Changed(issues []domain.Issue) (map[string]bool, error) {
	if !h.track {
		return nil, nil
	}
	changed := map[string]bool{}
	_, err := h.store.Update(h.boardID, func(b *Board) {
		// Tracking also keeps the board alive when it is not in the
		// recent list.
		b.LastOpened = h.store.now()
		if b.Seen == nil {
			b.Seen = map[string]time.Time{}
		}
		for _, is := range issues {
			if is.Updated.IsZero() {
				continue
			}
			seen, ok := b.Seen[is.Key]
			switch {
			case !ok:
				b.Seen[is.Key] = is.Updated
			case is.Updated.After(seen):
				changed[is.Key] = true
			}
		}
	})
	return changed, err
}

// MarkSeen records the issues' current updated times as seen.
func (h *History) MarkSeen(issues ...domain.Issue) error {
	if !h.track || len(issues) == 0 {
		return nil
	}
	_, err := h.store.Update(h.boardID, func(b *Board) {
		b.LastOpened = h.store.now() // else pruning drops a fresh entry
		if b.Seen == nil {
			b.Seen = map[string]time.Time{}
		}
		for _, is := range issues {
			if is.Updated.After(b.Seen[is.Key]) {
				b.Seen[is.Key] = is.Updated
			}
		}
	})
	return err
}
