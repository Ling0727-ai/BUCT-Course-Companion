package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"

	"buct-course-local/worker/internal/courseflow"
	ical "github.com/aanelson/iCalendar"
)

func applyICS(data []byte, state courseflow.State) (courseflow.State, int, error) {
	calendar, err := ical.Parse(bytes.NewReader(bytes.TrimPrefix(data, []byte("\uFEFF"))))
	if err != nil {
		return state, 0, fmt.Errorf("ICS 日历格式无效。")
	}
	beijing := time.FixedZone("Asia/Shanghai", 8*60*60)
	termStart, err := time.ParseInLocation("2006-01-02", state.Settings.TermStart, beijing)
	if err != nil {
		return state, 0, fmt.Errorf("请先设置有效的学期开始日期。")
	}
	termEnd := termStart.AddDate(0, 0, state.Settings.Weeks*7)
	courseIDs := make(map[string]bool, len(state.Courses))
	for _, course := range state.Courses {
		courseIDs[course.ID] = true
	}
	examIDs := make(map[string]bool, len(state.Exams))
	for _, exam := range state.Exams {
		examIDs[exam.ID] = true
	}
	var courses []courseflow.Course
	var exams []courseflow.Exam
	seen, skipped := 0, 0
	expander := ical.Expander{Floating: beijing}
	for occurrence, err := range expander.Occurrences(calendar, termStart, termEnd) {
		seen++
		if seen > 1200 {
			return state, 0, fmt.Errorf("当前学期的 ICS 事件超过 1200 条。")
		}
		if err != nil || occurrence.Start.IsDate || occurrence.End.IsDate {
			skipped++
			continue
		}
		event := ical.Event{Item: ical.Item{Component: occurrence.Component, Calendar: calendar}}
		begin, finish := occurrence.Start.In(beijing), occurrence.End.In(beijing)
		date, start, end := begin.Format("2006-01-02"), begin.Format("15:04"), finish.Format("15:04")
		week := state.Settings.TermWeek(begin)
		name := strings.TrimSpace(event.Summary())
		if week == 0 || date != finish.Format("2006-01-02") || start >= end || name == "" || event.Status() == "CANCELLED" {
			skipped++
			continue
		}
		location, note := strings.TrimSpace(event.Location()), strings.TrimSpace(event.Description())
		uid := event.UID()
		if strings.HasPrefix(uid, "exam-") && (strings.HasSuffix(uid, "@buct-course-local") || strings.HasSuffix(uid, "@buct-course-companion")) {
			id := calendarImportID(uid, occurrence.RecurrenceID.In(beijing).Format(time.RFC3339))
			if !examIDs[id] {
				exams = append(exams, courseflow.Exam{ID: id, Name: strings.TrimPrefix(name, "考试 · "), Date: date,
					Start: start, End: end, Location: location, Note: note})
				examIDs[id] = true
			}
			continue
		}
		if location == "" {
			location = "地点待定"
		}
		id := calendarImportID(name, date, start, end, location)
		course := courseflow.Course{ID: id, Name: name, Location: location, Start: start, End: end,
			Day: (int(begin.Weekday())+6)%7 + 1, WeekStart: week, WeekEnd: week, Parity: "all", Color: "mint", Note: note}
		for _, rule := range state.Settings.CalendarExceptions {
			if rule.Date == date && rule.Kind == "makeup" {
				course.Day = rule.SourceDay
				break
			}
		}
		if !state.OccursOn(course, begin) {
			skipped++
			continue
		}
		if !courseIDs[id] {
			// An ICS occurrence represents one date, including on a make-up day.
			monday := termStart.AddDate(0, 0, (week-1)*7)
			for offset := 0; offset < 7; offset++ {
				other := monday.AddDate(0, 0, offset)
				if otherDate := other.Format("2006-01-02"); otherDate != date && state.OccursOn(course, other) {
					course.ExcludeDates = append(course.ExcludeDates, otherDate)
				}
			}
			courses = append(courses, course)
			courseIDs[id] = true
		}
	}
	if seen == skipped {
		return state, 0, fmt.Errorf("ICS 中没有可导入的课程或考试，请核对学期起始日期和周数。")
	}
	state.Courses = slices.Concat(state.Courses, courses)
	state.Exams = slices.Concat(state.Exams, exams)
	return state, skipped, nil
}

func calendarImportID(parts ...string) string {
	return fmt.Sprintf("import-%x", sha256.Sum256([]byte(strings.Join(parts, "\x1f"))))
}
