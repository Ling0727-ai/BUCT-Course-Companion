//go:build !android

package main

import (
	"errors"

	"buct-course-local/worker/internal/course"
)

const hasSchoolBrowser = false

func openSchoolBrowser(string, []course.Cookie) error {
	return errors.New("embedded browser is unavailable")
}
func readSchoolBrowserSession() (string, string, string) { return "", "", "" }
func clearSchoolBrowserSession()                         {}
