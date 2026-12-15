package ui

import (
	"slices"
	"testing"

	"github.com/LiquidMonkey/jiraffe/internal/config"
)

func TestSettingNamesMatchConfig(t *testing.T) {
	if !slices.Equal(ThemeNames, config.Themes) {
		t.Errorf("ui.ThemeNames %v, config.Themes %v", ThemeNames, config.Themes)
	}
	if !slices.Equal(LayoutNames, config.Layouts) {
		t.Errorf("ui.LayoutNames %v, config.Layouts %v", LayoutNames, config.Layouts)
	}
	for _, name := range ThemeNames {
		if _, ok := themes[name]; !ok {
			t.Errorf("theme %q has no palette", name)
		}
	}
}

func TestSetTheme(t *testing.T) {
	t.Cleanup(func() { st = newStyles(ansiTheme) })
	if err := SetTheme("catppuccin-mocha"); err != nil {
		t.Fatal(err)
	}
	if st.th.Accent != themes[ThemeCatppuccinMocha].Accent {
		t.Error("SetTheme did not switch the styles")
	}
	if err := SetTheme("dracula"); err == nil {
		t.Error("unknown theme accepted")
	}
}
