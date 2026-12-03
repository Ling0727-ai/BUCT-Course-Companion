package main

import (
	"reflect"
	"strings"
	"testing"
	"time"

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

func TestFormatSchoolBrowserCookiesKeepsEachIssuer(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	cookies := []course.Cookie{
		{Name: "JSESSIONID", Value: "course", Domain: "course.buct.edu.cn", Path: "/meol", Secure: true, HTTPOnly: true},
		{Name: "TGC", Value: "current-sso", Domain: "sidportal.buct.edu.cn", Path: "/", Secure: true, HTTPOnly: true, SameSite: "None"},
		{Name: "TGC", Value: "legacy-sso", Domain: ".portal.buct.edu.cn", Path: "/cas", Secure: true, SameSite: "Lax"},
		{Name: "route", Value: "course-route", Domain: ".buct.edu.cn", Path: "/", Secure: true},
		{Name: "expired", Value: "old", Domain: "sidportal.buct.edu.cn", Path: "/", Expires: now.Unix()},
		{Name: "external", Value: "untrusted", Domain: "example.invalid", Path: "/"},
	}
	want := strings.Join([]string{
		"https://course.buct.edu.cn/\tJSESSIONID=course; Path=/meol; HttpOnly; Secure",
		"https://sidportal.buct.edu.cn/\tTGC=current-sso; Path=/; HttpOnly; Secure; SameSite=None",
		"https://portal.buct.edu.cn/\tTGC=legacy-sso; Path=/cas; Domain=portal.buct.edu.cn; Secure; SameSite=Lax",
		"https://course.buct.edu.cn/\troute=course-route; Path=/; Domain=buct.edu.cn; Secure",
		"",
	}, "\n")
	if got := formatSchoolBrowserCookies(cookies, now); got != want {
		t.Fatalf("unexpected browser cookie headers: %q", got)
	}
}
