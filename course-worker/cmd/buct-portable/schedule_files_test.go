package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"buct-course-local/worker/internal/courseflow"
)

func TestReadScheduleImportICS(t *testing.T) {
	state := courseflow.DefaultState()
	state.Settings.TermStart = "2026-09-07"
	state.Settings.Weeks = 4
	state.Revision = 3
	state.Settings.CalendarExceptions = []courseflow.CalendarException{{Date: "2026-09-26", Kind: "makeup", SourceDay: 1}}
	state.Courses = []courseflow.Course{{ID: "existing", Name: "线性代数", Location: "教室", Day: 2,
		Start: "10:00", End: "11:00", WeekStart: 1, WeekEnd: 1, Parity: "all"}}
	data := []byte("\uFEFF" + strings.Join([]string{
		"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//Schedule test//CN",
		"BEGIN:VEVENT", "UID:series", "DTSTART;TZID=Asia/Shanghai:20260907T080000", "DURATION:PT1H",
		"RRULE:FREQ=WEEKLY;COUNT=4", "EXDATE;TZID=Asia/Shanghai:20260914T080000",
		"SUMMARY:物理", " 实验", `LOCATION:实验楼\, 301`, `DESCRIPTION:第一行\n第二行`, "END:VEVENT",
		"BEGIN:VEVENT", "UID:series", "RECURRENCE-ID;TZID=Asia/Shanghai:20260928T080000",
		"DTSTART:20260929T080000", "DTEND:20260929T090000", "SUMMARY:物理实验调课", "END:VEVENT",
		"BEGIN:VEVENT", "UID:exam-physics@buct-course-local", "DTSTART:20260927T010000Z", "DTEND:20260927T030000Z",
		"SUMMARY:考试 · 物理", "END:VEVENT",
		"BEGIN:VEVENT", "UID:holiday", "DTSTART;VALUE=DATE:20260910", "SUMMARY:全天活动", "END:VEVENT",
		"END:VCALENDAR", "",
	}, "\r\n"))
	imported, skipped, err := readScheduleImport(".ics", data, state)
	if err != nil {
		t.Fatal(err)
	}
	if skipped != 1 || imported.Revision != 3 || len(imported.Courses) != 4 || imported.Courses[0].ID != "existing" || len(imported.Exams) != 1 {
		t.Fatalf("unexpected import: %+v, skipped %d", imported, skipped)
	}
	first, third, moved := imported.Courses[1], imported.Courses[2], imported.Courses[3]
	if first.Name != "物理实验" || first.Start != "08:00" || first.End != "09:00" || first.WeekStart != 1 ||
		first.Location != "实验楼, 301" || first.Note != "第一行\n第二行" || third.WeekStart != 3 ||
		len(third.ExcludeDates) != 1 || third.ExcludeDates[0] != "2026-09-26" || moved.WeekStart != 4 || moved.Day != 2 {
		t.Fatalf("unexpected course dates or details: %+v, %+v, %+v", first, third, moved)
	}
	if exam := imported.Exams[0]; exam.Name != "物理" || exam.Start != "09:00" || exam.End != "11:00" || exam.Date != "2026-09-27" {
		t.Fatalf("unexpected exam: %+v", exam)
	}
	again, _, err := readScheduleImport(".ics", data, imported)
	if err != nil || len(again.Courses) != len(imported.Courses) || len(again.Exams) != len(imported.Exams) {
		t.Fatalf("repeat import added duplicates: %+v, %v", again, err)
	}
	if _, _, err := readScheduleImport(".ics", []byte("{}"), state); err == nil || !strings.Contains(err.Error(), "ICS") {
		t.Fatalf("invalid calendar error: %v", err)
	}
	state.Settings.TermStart = "2026-10-05"
	if _, _, err := readScheduleImport(".ics", data, state); err == nil || !strings.Contains(err.Error(), "学期起始日期") {
		t.Fatalf("calendar outside the term error: %v", err)
	}
}

func TestReadScheduleImportRoundTrip(t *testing.T) {
	previousLocal := time.Local
	time.Local = time.FixedZone("Asia/Shanghai", 8*60*60)
	t.Cleanup(func() { time.Local = previousLocal })
	state := courseflow.DefaultState()
	state.Settings.TermStart = "2026-09-07"
	state.Revision = 8
	state.Courses = []courseflow.Course{{ID: "physics", Name: "物理实验", Location: "实验室", Day: 1,
		Start: "08:00", End: "09:00", WeekStart: 1, WeekEnd: 1, Parity: "all"}}
	state.Exams = []courseflow.Exam{{ID: "exam", Name: "物理", Date: "2026-09-14", Start: "09:00", End: "11:00"}}
	ics, err := exportICS(state)
	if err != nil {
		t.Fatal(err)
	}
	backup, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	current := state
	current.Revision, current.Courses, current.Exams = 2, nil, nil
	for extension, data := range map[string][]byte{".ics": ics, ".json": backup} {
		t.Run(extension, func(t *testing.T) {
			got, skipped, err := readScheduleImport(extension, data, current)
			if err != nil || skipped != 0 || got.Revision != current.Revision || len(got.Courses) != 1 || len(got.Exams) != 1 {
				t.Fatalf("round trip: %+v, skipped %d, %v", got, skipped, err)
			}
			if got.Courses[0].Start != "08:00" || got.Exams[0].Name != "物理" || got.Exams[0].Start != "09:00" {
				t.Fatalf("unexpected course or exam: %+v, %+v", got.Courses[0], got.Exams[0])
			}
		})
	}
	t.Run(".csv", func(t *testing.T) {
		csv := []byte("课程名称,星期,开始时间,结束时间,地点\n物理实验,1,08:00,09:00,实验室\n")
		got, skipped, err := readScheduleImport(".csv", csv, current)
		if err != nil || skipped != 0 || got.Revision != current.Revision || len(got.Courses) != 1 || got.Courses[0].Name != "物理实验" {
			t.Fatalf("CSV import: %+v, skipped %d, %v", got, skipped, err)
		}
	})
}
