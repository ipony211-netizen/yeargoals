package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ThemeSpec is a named color theme. Selecting one changes the whole window's
// accent palette (progress bars, chart bars, primary buttons, focus, etc.).
type ThemeSpec struct {
	ID          string
	Name        string
	Description string
	Accent      s.Color
	DarkAccent  s.Color
	AccentText  s.Color
}

var themes = []ThemeSpec{
	{ID: "ocean", Name: "深海蓝", Description: "沉稳专注，默认配色",
		Accent: s.Hex("#2563eb"), DarkAccent: s.Hex("#60a5fa"), AccentText: s.Hex("#ffffff")},
	{ID: "forest", Name: "森林绿", Description: "自然平和，适合长期打卡",
		Accent: s.Hex("#16a34a"), DarkAccent: s.Hex("#4ade80"), AccentText: s.Hex("#ffffff")},
	{ID: "sunset", Name: "落日橙", Description: "温暖有活力，激励行动",
		Accent: s.Hex("#ea580c"), DarkAccent: s.Hex("#fb923c"), AccentText: s.Hex("#ffffff")},
	{ID: "sakura", Name: "樱花粉", Description: "柔和轻盈，清新点缀",
		Accent: s.Hex("#db2777"), DarkAccent: s.Hex("#f472b6"), AccentText: s.Hex("#ffffff")},
	{ID: "violet", Name: "紫罗兰", Description: "理性优雅，略带神秘",
		Accent: s.Hex("#7c3aed"), DarkAccent: s.Hex("#a78bfa"), AccentText: s.Hex("#ffffff")},
	{ID: "graphite", Name: "石墨灰", Description: "极简克制，低调中性",
		Accent: s.Hex("#475569"), DarkAccent: s.Hex("#94a3b8"), AccentText: s.Hex("#ffffff")},
}

func themeByID(id string) ThemeSpec {
	for _, t := range themes {
		if t.ID == id {
			return t
		}
	}
	return themes[0]
}

func buildTheme(dark bool, spec ThemeSpec) *ui.Theme {
	var t ui.Theme
	if dark {
		t = *ui.DarkTheme()
	} else {
		t = *ui.LightTheme()
	}
	accent := spec.Accent
	if dark {
		accent = spec.DarkAccent
	}
	t.Accent = accent
	t.AccentHover = accent.Mix(s.Hex("#000000"), 0.12)
	t.AccentPressed = accent.Mix(s.Hex("#000000"), 0.22)
	t.AccentText = spec.AccentText
	return &t
}
