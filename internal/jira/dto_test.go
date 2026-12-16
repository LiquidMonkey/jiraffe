package jira

import (
	"encoding/json"
	"testing"
)

// A parent at story level or below is the story of a subtask; above it, the
// epic. Without the parent's level, the issue's own level decides.
func TestParentAndEpic(t *testing.T) {
	tests := []struct {
		name, fields       string
		wantParent, wantEp string
	}{
		{"subtask under story", `"issuetype":{"hierarchyLevel":-1},"parent":{"key":"S-1","fields":{"summary":"Story","issuetype":{"hierarchyLevel":0}}}`, "S-1 Story", ""},
		{"story under epic", `"issuetype":{"hierarchyLevel":0},"parent":{"key":"E-1","fields":{"summary":"Epic","issuetype":{"hierarchyLevel":1}}}`, "", "E-1 Epic"},
		{"subtask, parent level missing", `"issuetype":{"hierarchyLevel":-1},"parent":{"key":"S-1","fields":{"summary":"Story"}}`, "S-1 Story", ""},
		{"no levels at all", `"parent":{"key":"E-1","fields":{"summary":"Epic"}}`, "", "E-1 Epic"},
		{"legacy epic next to story parent", `"issuetype":{"hierarchyLevel":-1},"parent":{"key":"S-1","fields":{"summary":"Story","issuetype":{"hierarchyLevel":0}}},"epic":{"key":"E-2","name":"Menus"}`, "S-1 Story", "E-2 Menus"},
		{"parent wins over legacy epic", `"parent":{"key":"E-1","fields":{"summary":"Epic","issuetype":{"hierarchyLevel":1}}},"epic":{"key":"E-2","name":"Menus"}`, "", "E-1 Epic"},
		{"neither", ``, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var d issueDTO
			if err := json.Unmarshal([]byte(`{"key":"A-1","fields":{`+tt.fields+`}}`), &d); err != nil {
				t.Fatal(err)
			}
			is := d.toDomain()
			if is.Parent != tt.wantParent || is.Epic != tt.wantEp {
				t.Errorf("parent = %q, epic = %q; want %q, %q", is.Parent, is.Epic, tt.wantParent, tt.wantEp)
			}
		})
	}
}
