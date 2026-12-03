package main

import (
	"reflect"
	"testing"

	"buct-course-local/worker/internal/course"
)

func TestParseCourseBrowserCookies(t *testing.T) {
	got := parseCourseBrowserCookies("JSESSIONID=course; route=campus; JSESSIONID=root", "JSESSIONID=root; route=campus")
	want := []course.Cookie{
		{Name: "JSESSIONID", Value: "course", Domain: "course.buct.edu.cn", Path: "/meol", Secure: true},
		{Name: "route", Value: "campus", Domain: "course.buct.edu.cn", Path: "/", Secure: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected cookie scopes: %+v", got)
	}
	if got := parseCourseBrowserCookies("", "JSESSIONID=irrelevant"); len(got) != 0 {
		t.Fatalf("unexpected cookies outside the course path: %+v", got)
	}
}
