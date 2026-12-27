package main

import (
	"testing"
)

func TestProgressAndSummary(t *testing.T) {
	goals := []Goal{
		{ID: "g1", Year: 2026, Title: "读书", Target: 24, Unit: "本"},
		{ID: "g2", Year: 2026, Title: "跑步", Target: 100, Unit: "公里"},
	}
	entries := []Entry{
		{GoalID: "g1", Day: "2026-03-01", Amount: 12},
		{GoalID: "g1", Day: "2026-03-02", Amount: 12},
		{GoalID: "g2", Day: "2026-03-01", Amount: 25},
	}
	s := summaryOf(goals, entries, "2026-03-02")
	if s.Total != 2 || s.Completed != 1 {
		t.Fatalf("total=%d completed=%d, want 2 and 1", s.Total, s.Completed)
	}
	if s.AvgPercent < 62.4 || s.AvgPercent > 62.6 {
		t.Fatalf("avg=%v, want 62.5", s.AvgPercent)
	}
	if got := amountFor(entries, "g1", "2026-03-02"); got != 12 {
		t.Fatalf("today g1 = %v, want 12", got)
	}
	if p := s.Progress[0]; !p.Complete || p.Percent != 100 {
		t.Fatalf("g1 progress = %+v", p)
	}
	if p := s.Progress[1]; p.Complete || p.Percent != 25 {
		t.Fatalf("g2 progress = %+v", p)
	}
}

func TestNewTodayAmount(t *testing.T) {
	cases := []struct {
		before, today, total, want float64
	}{
		{14, 14, 15, 15}, // 今天已记 14，累计改成 15 → 今天改成 15
		{14, 0, 15, 1},   // 之前记 14、今天还没记，累计改成 15 → 今天新增 1
		{14, 14, 14, 14}, // 没变化
		{14, 14, 0, 0},   // 撤销今天
	}
	for _, c := range cases {
		if got := newTodayAmount(c.before, c.today, c.total); got != c.want {
			t.Errorf("newTodayAmount(%v,%v,%v)=%v, want %v", c.before, c.today, c.total, got, c.want)
		}
	}
}

func TestCalendarAndTrendHelpers(t *testing.T) {
	goals := []Goal{
		{ID: "g1", Title: "读书", Category: "学习成长", Target: 20, Unit: "本"},
		{ID: "g2", Title: "跑步", Category: "", Target: 100, Unit: "公里"},
		{ID: "g3", Title: "早起", Category: "健康运动", Target: 360, Unit: "天"},
	}
	if got := initialCategory(nil); got != "其他" {
		t.Fatalf("initialCategory(nil) = %q", got)
	}
	if got := initialCategory(&goals[0]); got != "学习成长" {
		t.Fatalf("initialCategory(g1) = %q", got)
	}

	groups := groupedGoals(goals)
	if len(groups) != 3 || groups[0].Category != "学习成长" ||
		groups[1].Category != "健康运动" || groups[2].Category != "其他" {
		t.Fatalf("groups = %+v", groups)
	}
	if len(groups[0].Goals) != 1 || len(groups[1].Goals) != 1 || len(groups[2].Goals) != 1 {
		t.Fatalf("group sizes = %d, %d, %d", len(groups[0].Goals), len(groups[1].Goals), len(groups[2].Goals))
	}

	entries := []Entry{
		{GoalID: "g1", Day: "2026-01-10", Amount: 2},
		{GoalID: "g1", Day: "2026-03-05", Amount: 3},
		{GoalID: "g2", Day: "2026-03-05", Amount: 8},
		{GoalID: "g1", Day: "2025-12-31", Amount: 1},
	}
	if got := dailyTotal(entries, "2026-03-05"); got != 11 {
		t.Fatalf("dailyTotal = %v, want 11", got)
	}
	days, _ := checkinDays(entries, "2026-03")
	if days != 1 {
		t.Fatalf("March checkin days = %d, want 1", days)
	}
	days, _ = checkinDays(entries, "2026-")
	if days != 2 {
		t.Fatalf("year checkin days = %d, want 2", days)
	}

	if got := dayBrief(entries, goals, "2026-03-05"); got != "读书 3本 · 跑步 8公里" {
		t.Fatalf("dayBrief = %q", got)
	}
	if got := len(entriesOfDay(entries, "2026-03-05")); got != 2 {
		t.Fatalf("entriesOfDay = %d, want 2", got)
	}

	pts := monthlySeries(2026, "g1", entries)
	if pts[0].Added != 2 || pts[2].Added != 3 || pts[2].Cum != 5 || pts[11].Cum != 5 {
		t.Fatalf("monthlySeries = %+v", pts)
	}
}

func TestParseRecoveryToken(t *testing.T) {
	cases := []struct{ in, want string }{
		{"yeargoals://reset-password#access_token=TOKEN123&type=recovery&refresh_token=R", "TOKEN123"},
		{"https://example.com/#access_token=ABC&type=recovery", "ABC"},
		{"https://example.com/?access_token=XYZ&type=recovery", "XYZ"},
		{"eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.sig", "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.sig"},
		{"", ""},
	}
	for _, c := range cases {
		if got := parseRecoveryToken(c.in); got != c.want {
			t.Errorf("parseRecoveryToken(%q)=%q, want %q", c.in, got, c.want)
		}
	}
}

func TestFmtNum(t *testing.T) {
	if fmtNum(24) != "24" || fmtNum(12.5) != "12.5" || fmtNum(3.125) != "3.12" {
		t.Fatalf("fmtNum results: %q %q %q", fmtNum(24), fmtNum(12.5), fmtNum(3.125))
	}
}
