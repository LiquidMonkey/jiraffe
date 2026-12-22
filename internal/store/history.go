package store

import (
	"strconv"
	"time"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// recent and track are the recent_boards and track_changes settings.
type History struct {
	store         *Store
	boardID       int
	recent, track bool
}

func NewHistory(s *Store, boardID int, recent, track bool) *History {
	return &History{store: s, boardID: boardID, recent: recent, track: track}
}

func (h *History) Tracking() bool { return h.track }

// No-op when recent_boards is off.
func (h *History) Opened(name string) error {
	if !h.recent {
		return nil
	}
	return h.update(func(b *Board) {
		b.Name = name
		b.Recent = true
	})
}

// Stamps LastOpened, else pruning drops an entry that is in use.
func (h *History) update(fn func(*Board)) error {
	return h.store.Update(h.boardID, func(b *Board) {
		b.LastOpened = h.store.now()
		fn(b)
	})
}

// ok is false when none is remembered or recent_boards is off. An entry from
// before views had names gives all or open.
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

// No-op when recent_boards is off.
func (h *History) SaveView(groupBy, mode string) error {
	if !h.recent {
		return nil
	}
	return h.update(func(b *Board) {
		b.View = &View{GroupBy: groupBy, Mode: mode}
	})
}

// Issues new to jiraffe are recorded as seen and left out, so only changes
// after a first look count. Those new on the board since that look come back
// with Snapshot.New, until they are marked seen. sprintID is 0 for the whole
// board. An entry from before snapshots gets one when the issue did not change
// since. Nil when tracking is off.
func (h *History) Seen(sprintID int, issues []domain.Issue) (map[string]domain.Seen, error) {
	if !h.track {
		return nil, nil
	}
	var out map[string]domain.Seen
	// update stamps LastOpened, so tracking also keeps the board alive
	// when it is not in the recent list.
	err := h.update(func(b *Board) {
		var known []domain.Issue
		now, looked := h.store.now(), b.Looks[sprintID]
		if b.Loaded == nil {
			b.Loaded = map[string]time.Time{}
		}
		if b.Looks == nil {
			b.Looks = map[int]time.Time{}
		}
		b.Looks[sprintID] = now
		for _, is := range issues {
			if is.Updated.IsZero() {
				continue
			}
			b.Loaded[is.Key] = now
			at, ok := b.Seen[is.Key]
			if !ok || (!is.Updated.After(at) && !hasSnap(b, is.Key)) {
				record(b, is)
				if !ok && isNew(is, looked) {
					b.Snaps[is.Key] = newSnap(is)
					known = append(known, is)
				}
				continue
			}
			known = append(known, is)
		}
		out = seenOf(b, known)
	})
	return out, err
}

// As Seen, but writes nothing: looking at a board's counts is not opening it.
func (h *History) Peek(sprintID int, issues []domain.Issue) (map[string]domain.Seen, error) {
	if !h.track {
		return nil, nil
	}
	st, err := h.store.Load()
	b := st.Boards[strconv.Itoa(h.boardID)]
	if b == nil {
		return nil, err
	}
	out := seenOf(b, issues)
	for _, is := range issues {
		if !hasSeen(b, is.Key) && isNew(is, b.Looks[sprintID]) {
			snap := newSnap(is)
			out[is.Key] = domain.Seen{At: is.Updated, Snap: &snap}
		}
	}
	return out, err
}

// Jira's search lags and its clock is not ours.
const lookSlack = time.Hour

// For an issue without an entry. looked is the last look at the same sprint:
// zero marks nothing, since on a first look everything would be new (ADR 0024).
// Not updated since then means it was there already, e.g. in another view.
func isNew(is domain.Issue, looked time.Time) bool {
	return !looked.IsZero() && is.StatusCategory != domain.CategoryDone && is.Updated.After(looked.Add(-lookSlack))
}

func newSnap(is domain.Issue) domain.Snapshot {
	s := domain.Snap(is)
	s.New = true
	return s
}

func seenOf(b *Board, issues []domain.Issue) map[string]domain.Seen {
	out := map[string]domain.Seen{}
	for _, is := range issues {
		at, ok := b.Seen[is.Key]
		if !ok {
			continue
		}
		s := domain.Seen{At: at}
		if snap, ok := b.Snaps[is.Key]; ok {
			s.Snap = &snap
		}
		out[is.Key] = s
	}
	return out
}

// Puts back what Seen returned before the issue was marked read. The one case
// where the seen time goes back.
func (h *History) MarkUnread(issueKey string, was domain.Seen) error {
	if !h.track {
		return nil
	}
	return h.update(func(b *Board) {
		if b.Seen == nil {
			b.Seen = map[string]time.Time{}
		}
		b.Seen[issueKey] = was.At
		delete(b.Snaps, issueKey)
		if was.Snap == nil {
			return
		}
		if b.Snaps == nil {
			b.Snaps = map[string]domain.Snapshot{}
		}
		b.Snaps[issueKey] = *was.Snap
	})
}

// The marks work with either setting on: they are neither recent boards nor
// change markers.
func (h *History) Handled() (map[string]time.Time, error) { return h.store.Handled() }

func (h *History) SetHandled(issueKey string, comment time.Time) error {
	return h.store.SetHandled(issueKey, comment)
}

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

// Other changes keep their marker. Issues without a snapshot are left alone.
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

func hasSeen(b *Board, key string) bool {
	_, ok := b.Seen[key]
	return ok
}

func hasSnap(b *Board, key string) bool {
	_, ok := b.Snaps[key]
	return ok
}

// The stored updated time never goes back (only MarkUnread does that).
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
