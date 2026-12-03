package main

import (
	"net/http"
	"net/url"
	"time"

	"buct-course-local/worker/internal/course"
	"buct-course-local/worker/internal/portable"
)

const courseSite = "https://course.buct.edu.cn"
const courseWebLogin = courseSite + "/meol/homepage/common/sso_login.jsp"

func (c *companion) openSchoolPage(address *url.URL) {
	if !hasSchoolBrowser {
		if err := c.app.OpenURL(address); err != nil {
			c.setStatus("无法打开系统浏览器。")
		}
		return
	}
	if address.Host == "course.buct.edu.cn" {
		c.launchSchoolBrowser(address.String(), func() { c.connectBrowserSession(nil) })
	} else {
		c.launchSchoolBrowser(address.String(), nil)
	}
}

func (c *companion) loginInBrowser(then func()) {
	c.launchSchoolBrowser(courseWebLogin, func() { c.connectBrowserSession(then) })
}

func (c *companion) launchSchoolBrowser(address string, returned func()) {
	if c.busy && returned != nil {
		c.setStatus("请等待同步完成。")
		return
	}
	if err := openSchoolBrowser(address, c.cookies); err != nil {
		c.setStatus("无法打开内置浏览器，请检查 Android System WebView 是否可用。")
		return
	}
	c.browserReturn = returned
}

func (c *companion) connectBrowserSession(then func()) {
	userAgent, scoped, root := readSchoolBrowserSession()
	cookies := parseCourseBrowserCookies(scoped, root)
	if len(cookies) == 0 {
		if then != nil {
			c.setStatus("请在学校页面完成登录后，再返回课伴。")
		}
		return
	}
	c.run(course.Request{Mode: "session", Cookies: cookies, UserAgent: userAgent}, portable.Account{}, "正在验证网页登录…", func(result course.Result) {
		if message := safeError(result); message != "" {
			c.setStatus(message)
			return
		}
		c.updateAccount()
		c.setStatus("学校账号已连接。")
		if then != nil {
			then()
		} else if c.nextSync.IsZero() {
			c.nextSync = time.Now()
		}
	})
}

func parseCourseBrowserCookies(scoped, root string) []course.Cookie {
	rootCookies, _ := http.ParseCookie(root)
	rootValues := make(map[string]string, len(rootCookies))
	for _, cookie := range rootCookies {
		rootValues[cookie.Name] = cookie.Value
	}
	cookies, _ := http.ParseCookie(scoped)
	var result []course.Cookie
	seen := make(map[string]bool, len(cookies))
	for _, cookie := range cookies {
		// WebView returns the most specific cookie first and omits its path.
		if seen[cookie.Name] {
			continue
		}
		seen[cookie.Name] = true
		path := "/meol"
		if value, ok := rootValues[cookie.Name]; ok && value == cookie.Value {
			path = "/"
		}
		result = append(result, course.Cookie{Name: cookie.Name, Value: cookie.Value, Domain: "course.buct.edu.cn", Path: path, Secure: true})
	}
	return result
}
