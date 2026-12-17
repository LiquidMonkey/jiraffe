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
	return h.update(func(b *Board) {
		b.Name = name
		b.Recent = true
	})
}

// update changes this board's entry. It also stamps LastOpened, else
// pruning drops an entry that is in use.
func (h *History) update(fn func(*Board)) error {
	return h.store.Update(h.boardID, func(b *Board) {
		b.LastOpened = h.store.now()
		fn(b)
	})
}

// LastView returns the board's last grouping and view (all, open or
// digest); ok is false when none is remembered or recent_boards is off.
// An entry from before views had names gives all or open.
func (h *History) LastView() (groupBy, mode string, ok bool) {
	if !h.recent {
		return "", "", false
	}
	st, _ := h.store.Load()
	b := st.Boards[strconv.Itoa(h.boardID)]
	if b == nil || b.View == nil {
		return "", "", false
	}
	mode = b.View.Mode
	if mode == "" {
		mode = "open"
		if b.View.All {
			mode = "all"
		}
	}
	return b.View.GroupBy, mode, true
}

// SaveView remembers the board's grouping and view. It does nothing when
// recent_boards is off.
func (h *History) SaveView(groupBy, mode string) error {
	if !h.recent {
		return nil
	}
	return h.update(func(b *Board) {
		b.View = &View{GroupBy: groupBy, Mode: mode}
	})
}

// Seen returns, per issue, when the user last saw it and what it looked
// like then. Issues new to jiraffe are recorded as seen and left out, so
// only changes after a first look count. An entry from before snapshots
// gets one when the issue did not change since. It returns nil when
// tracking is off.
func (h *History) Seen(issues []domain.Issue) (map[string]domain.Seen, error) {
	if !h.track {
		return nil, nil
	}
	out := map[string]domain.Seen{}
	// update stamps LastOpened, so tracking also keeps the board alive
	// when it is not in the recent list.
	err := h.update(func(b *Board) {
		for _, is := range issues {
			if is.Updated.IsZero() {
				continue
			}
			at, ok := b.Seen[is.Key]
			if !ok || (!is.Updated.After(at) && !hasSnap(b, is.Key)) {
				record(b, is)
				continue
			}
			s := domain.Seen{At: at}
			if snap, ok := b.Snaps[is.Key]; ok {
				s.Snap = &snap
			}
			out[is.Key] = s
		}
	})
	return out, err
}

// MarkSeen records the issues as seen as they are now.
func (h *History) MarkSeen(issues ...domain.Issue) error {
	if !h.track || len(issues) == 0 {
		return nil
	}
	return h.update(func(b *Board) {
		for _, is := range issues {
			record(b, is)
		}
	})
}

// MarkStatusSeen records only the issues' current status as seen: other
// changes keep their marker. Issues without a snapshot are left alone.
func (h *History) MarkStatusSeen(issues ...domain.Issue) error {
	if !h.track || len(issues) == 0 {
		return nil
	}
	return h.update(func(b *Board) {
		for _, is := range issues {
			snap, ok := b.Snaps[is.Key]
			if !ok {
				continue
			}
			snap.StatusID, snap.Status, snap.StatusCategory = is.StatusID, is.Status, is.StatusCategory
			b.Snaps[is.Key] = snap
		}
	})
}

func hasSnap(b *Board, key string) bool {
	_, ok := b.Snaps[key]
	return ok
}

// record stores an issue's updated time (never going back) and snapshot.
func record(b *Board, is domain.Issue) {
	if b.Seen == nil {
		b.Seen = map[string]time.Time{}
	}
	if b.Snaps == nil {
		b.Snaps = map[string]domain.Snapshot{}
	}
	if is.Updated.After(b.Seen[is.Key]) {
		b.Seen[is.Key] = is.Updated
	}
	b.Snaps[is.Key] = domain.Snap(is)
}
