package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Goal is one quantifiable yearly target.
type Goal struct {
	ID        string  `json:"id,omitempty"`
	UserID    string  `json:"user_id,omitempty"`
	Year      int     `json:"year"`
	Title     string  `json:"title"`
	Target    float64 `json:"target"`
	Unit      string  `json:"unit"`
	Category  string  `json:"category,omitempty"`
	Note      string  `json:"note"`
	CreatedAt string  `json:"created_at,omitempty"`
}

// Entry is the amount done for one goal on one day.
type Entry struct {
	ID     string  `json:"id,omitempty"`
	UserID string  `json:"user_id,omitempty"`
	GoalID string  `json:"goal_id"`
	Day    string  `json:"day"` // YYYY-MM-DD
	Amount float64 `json:"amount"`
}

type goalProgress struct {
	Goal     Goal
	Done     float64
	Today    float64
	Percent  float64
	Days     int
	Complete bool
}

type yearSummary struct {
	Total      int
	Completed  int
	AvgPercent float64
	Progress   []goalProgress
}

func todayStr() string { return time.Now().Format("2006-01-02") }

var categories = []string{"学习成长", "健康运动", "生活财务", "兴趣娱乐", "工作事业", "其他"}

func initialCategory(g *Goal) string {
	if g == nil {
		return "其他"
	}
	return categoryOf(g.Category)
}

func categoryOf(c string) string {
	for _, k := range categories {
		if k == c {
			return k
		}
	}
	return "其他"
}

// groupedGoals returns goals grouped by category in preset order.
func groupedGoals(goals []Goal) []struct {
	Category string
	Goals    []Goal
} {
	byCat := map[string][]Goal{}
	for _, g := range goals {
		c := categoryOf(g.Category)
		byCat[c] = append(byCat[c], g)
	}
	var out []struct {
		Category string
		Goals    []Goal
	}
	for _, c := range categories {
		if gs := byCat[c]; len(gs) > 0 {
			out = append(out, struct {
				Category string
				Goals    []Goal
			}{c, gs})
		}
	}
	return out
}

func entriesOfDay(entries []Entry, day string) []Entry {
	var out []Entry
	for _, e := range entries {
		if e.Day == day {
			out = append(out, e)
		}
	}
	return out
}

func goalByID(goals []Goal, id string) (Goal, bool) {
	for _, g := range goals {
		if g.ID == id {
			return g, true
		}
	}
	return Goal{}, false
}

// dayBrief returns a compact summary of a day's check-ins, e.g. "读书 1 · 早起 10".
func dayBrief(entries []Entry, goals []Goal, day string) string {
	parts := make([]string, 0)
	for _, e := range entriesOfDay(entries, day) {
		g, ok := goalByID(goals, e.GoalID)
		name := "目标"
		unit := ""
		if ok {
			name = g.Title
			unit = g.Unit
		}
		parts = append(parts, fmt.Sprintf("%s %s%s", name, fmtNum(e.Amount), unit))
	}
	if len(parts) > 3 {
		return strings.Join(parts[:3], " · ") + " …"
	}
	return strings.Join(parts, " · ")
}

// dailyTotal sums all entries on a given day (across goals).
func dailyTotal(entries []Entry, day string) float64 {
	var sum float64
	for _, e := range entries {
		if e.Day == day {
			sum += e.Amount
		}
	}
	return sum
}

func checkinDays(entries []Entry, prefix string) (days int, total float64) {
	seen := map[string]bool{}
	for _, e := range entries {
		if !strings.HasPrefix(e.Day, prefix) {
			continue
		}
		seen[e.Day] = true
		total += e.Amount
	}
	return len(seen), total
}

type monthPoint struct {
	Label   string // "1月"
	Prefix  string // "2026-01"
	Added   float64
	Cum     float64
}

// monthlySeries returns 12 monthly points for one goal in a year.
func monthlySeries(year int, goalID string, entries []Entry) []monthPoint {
	out := make([]monthPoint, 12)
	for i := range out {
		out[i] = monthPoint{
			Label:  fmt.Sprintf("%d月", i+1),
			Prefix: fmt.Sprintf("%04d-%02d", year, i+1),
		}
	}
	var cum float64
	for _, e := range entries {
		if e.GoalID != goalID || !strings.HasPrefix(e.Day, fmt.Sprintf("%04d-", year)) {
			continue
		}
		m, err := strconv.Atoi(e.Day[5:7])
		if err != nil {
			continue
		}
		m--
		if m >= 0 && m < 12 {
			out[m].Added += e.Amount
		}
	}
	for i := range out {
		cum += out[i].Added
		out[i].Cum = cum
	}
	return out
}

// newTodayAmount converts an updated cumulative total into the value to store
// for today, so updating the same day is an upsert rather than a duplicate insert.
func newTodayAmount(totalBefore, todayExisting, newTotal float64) float64 {
	return todayExisting + (newTotal - totalBefore)
}

func amountFor(entries []Entry, goalID, day string) float64 {
	var sum float64
	for _, e := range entries {
		if e.GoalID == goalID && e.Day == day {
			sum += e.Amount
		}
	}
	return sum
}

func progressOf(goals []Goal, entries []Entry, today string) []goalProgress {
	out := make([]goalProgress, 0, len(goals))
	for _, g := range goals {
		var done, todayAmt float64
		days := 0
		for _, e := range entries {
			if e.GoalID != g.ID {
				continue
			}
			done += e.Amount
			days++
			if e.Day == today {
				todayAmt += e.Amount
			}
		}
		pct := 0.0
		if g.Target > 0 {
			pct = done / g.Target * 100
		}
		out = append(out, goalProgress{
			Goal: g, Done: done, Today: todayAmt,
			Percent: pct, Days: days, Complete: done >= g.Target && g.Target > 0,
		})
	}
	return out
}

func summaryOf(goals []Goal, entries []Entry, today string) yearSummary {
	ps := progressOf(goals, entries, today)
	s := yearSummary{Total: len(ps), Progress: ps}
	var sum float64
	for _, p := range ps {
		if p.Complete {
			s.Completed++
		}
		sum += math.Min(p.Percent, 100)
	}
	if len(ps) > 0 {
		s.AvgPercent = sum / float64(len(ps))
	}
	return s
}

func fmtNum(v float64) string {
	if v == math.Trunc(v) {
		return fmt.Sprintf("%.0f", v)
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
}

func (s *sbClient) fetchYear(year int) ([]Goal, []Entry, error) {
	gp := fmt.Sprintf("/rest/v1/goals?year=eq.%d&order=created_at.asc", year)
	b, err := s.api(httpGet, gp, nil, "")
	if err != nil {
		return nil, nil, err
	}
	var goals []Goal
	if err := json.Unmarshal(b, &goals); err != nil {
		return nil, nil, err
	}
	entries := []Entry{}
	if len(goals) == 0 {
		return goals, entries, nil
	}
	ids := make([]string, len(goals))
	for i, g := range goals {
		ids[i] = g.ID
	}
	ep := "/rest/v1/entries?goal_id=in.(" + strings.Join(ids, ",") + ")&order=day.asc"
	b, err = s.api(httpGet, ep, nil, "")
	if err != nil {
		return nil, nil, err
	}
	if err := json.Unmarshal(b, &entries); err != nil {
		return nil, nil, err
	}
	return goals, entries, nil
}

const (
	httpGet    = "GET"
	httpPost   = "POST"
	httpPatch  = "PATCH"
	httpDelete = "DELETE"
)

// categoryColumnMissing is set when the database hasn't run migration-categories.sql yet.
var categoryColumnMissing bool

func isMissingCategory(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "category") &&
		(strings.Contains(msg, "could not find") || strings.Contains(msg, "does not exist"))
}

func goalBodyWithoutCategory(g Goal) map[string]any {
	return map[string]any{
		"user_id": g.UserID, "year": g.Year, "title": g.Title,
		"target": g.Target, "unit": g.Unit, "note": g.Note,
	}
}

func (s *sbClient) createGoal(g Goal) (Goal, error) {
	g.UserID = s.cfg.UserID
	g.ID = ""
	g.CreatedAt = ""
	b, err := s.api(httpPost, "/rest/v1/goals", g, "return=representation")
	if isMissingCategory(err) {
		categoryColumnMissing = true
		b, err = s.api(httpPost, "/rest/v1/goals", goalBodyWithoutCategory(g), "return=representation")
	}
	if err != nil {
		return Goal{}, err
	}
	var out []Goal
	if err := json.Unmarshal(b, &out); err != nil {
		return Goal{}, err
	}
	if len(out) == 0 {
		return Goal{}, fmt.Errorf("创建目标未返回结果")
	}
	return out[0], nil
}

func (s *sbClient) updateGoal(g Goal) error {
	body := map[string]any{
		"title": g.Title, "target": g.Target, "unit": g.Unit,
		"category": categoryOf(g.Category), "note": g.Note,
	}
	_, err := s.api(httpPatch, "/rest/v1/goals?id=eq."+url.QueryEscape(g.ID), body, "return=representation")
	if isMissingCategory(err) {
		categoryColumnMissing = true
		delete(body, "category")
		_, err = s.api(httpPatch, "/rest/v1/goals?id=eq."+url.QueryEscape(g.ID), body, "return=representation")
	}
	return err
}

func (s *sbClient) deleteGoal(id string) error {
	_, err := s.api(httpDelete, "/rest/v1/goals?id=eq."+url.QueryEscape(id), nil, "")
	return err
}

func (s *sbClient) setEntry(goalID, day string, amount float64) error {
	if amount <= 0 {
		path := "/rest/v1/entries?goal_id=eq." + url.QueryEscape(goalID) + "&day=eq." + day
		_, err := s.api(httpDelete, path, nil, "")
		return err
	}
	body := map[string]any{
		"user_id": s.cfg.UserID, "goal_id": goalID, "day": day, "amount": amount,
	}
	_, err := s.api(httpPost, "/rest/v1/entries?on_conflict=goal_id,day", body, "resolution=merge-duplicates,return=representation")
	return err
}

// copyGoals copies all goals from one year to another, with no entries.
func (s *sbClient) copyGoals(fromYear, toYear int) ([]Goal, error) {
	oldGoals, _, err := s.fetchYear(fromYear)
	if err != nil {
		return nil, err
	}
	var created []Goal
	for _, g := range oldGoals {
		g.ID = ""
		g.CreatedAt = ""
		g.Year = toYear
		ng, err := s.createGoal(g)
		if err != nil {
			return created, err
		}
		created = append(created, ng)
	}
	return created, nil
}
