package domain

import (
	"strings"
	"testing"
	"time"
)

func TestBranches(t *testing.T) {
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	for summary, want := range map[string]string{
		"Pontoon configurator":       "202612_pontoon-configurator",
		"Privé café’s €5 – één":      "202612_prive-cafes-5-een",
		`x"; rm -rf ~ $(id) | ../..`: "202612_x-rm-rf-id",
		"BE -  Opstarten":            "202612_opstarten",
		"fe: Opstarten":              "202612_opstarten",
		"PO Test -  Opstarten":       "202612_opstarten",
		"GO test - BE overzicht":     "202612_be-overzicht",
		"Go live plan":               "202612_go-live-plan",
		"Go-live checklist":          "202612_go-live-checklist",
		"PO-nummer toevoegen":        "202612_po-nummer-toevoegen",
		"GO test-plan":               "202612_go-test-plan",
		"BE- Opstarten":              "202612_opstarten",
		"BE -Opstarten":              "202612_opstarten",
		"fe:Opstarten":               "202612_opstarten",
		"Best-of lijst":              "202612_best-of-lijst",
		"日本":                         "",
		strings.Repeat("word ", 30):  "202612_" + strings.TrimSuffix(strings.Repeat("word-", 10), "-"),
	} {
		if got := NameBranch(Issue{Summary: summary}, now); got != want {
			t.Errorf("NameBranch(%q) = %q, want %q", summary, got, want)
		}
	}
	for key, want := range map[string]string{"WEB-12": "202612_WEB-12", "A-1;`id`": "202612_A-1id"} {
		if got := KeyBranch(Issue{Key: key}, now); got != want {
			t.Errorf("KeyBranch(%q) = %q, want %q", key, got, want)
		}
	}
}
