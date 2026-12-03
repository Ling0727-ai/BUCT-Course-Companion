package main

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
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
	switch address.Host {
	case "course.buct.edu.cn":
		c.reuseSchoolCredentials("session", func(bool) {
			c.launchSchoolBrowser(address.String(), func() { c.connectBrowserSession(nil) })
		})
	case "i.buct.edu.cn", "portal.buct.edu.cn", "sidportal.buct.edu.cn":
		c.reuseSchoolCredentials("login", func(bool) { c.launchSchoolBrowser(address.String(), nil) })
	default:
		c.launchSchoolBrowser(address.String(), nil)
	}
}

func (c *companion) loginInBrowser(then func()) {
	c.reuseSchoolCredentials("session", func(authenticated bool) {
		if authenticated && then != nil {
			c.updateAccount()
			then()
			return
		}
		c.launchSchoolBrowser(courseWebLogin, func() { c.connectBrowserSession(then) })
	})
}

func (c *companion) reuseSchoolCredentials(mode string, done func(bool)) {
	if c.busy {
		c.setStatus("请等待同步完成。")
		return
	}
	attempt := func() {
		userAgent, _, _ := readSchoolBrowserSession()
		c.run(course.Request{Mode: mode, UserAgent: userAgent}, c.account, "正在复用已保存的学校凭证…", func(result course.Result) {
			verified := safeError(result) == ""
			if verified {
				c.setStatus("")
			} else {
				c.setStatus("自动登录未完成，请在学校页面继续认证。")
			}
			done(verified)
		})
	}
	if c.account.StudentID != "" || mode == "session" && len(c.cookies) > 0 {
		attempt()
		return
	}
	if len(c.cookies) == 0 {
		if saved, err := c.store.Vault(); err == nil && len(saved) > 0 {
			c.unlockAccount(attempt, func() { done(false) })
			return
		}
	}
	done(false)
}

func (c *companion) launchSchoolBrowser(address string, returned func()) {
	if c.busy && returned != nil {
		c.setStatus("请等待同步完成。")
		return
	}
	cookies := slices.Concat(c.cookies, c.identityCookies)
	if err := openSchoolBrowser(address, cookies); err != nil {
		c.setStatus("无法打开内置浏览器，请检查 Android System WebView 是否可用。")
		return
	}
	c.browserReturn = returned
}

func formatSchoolBrowserCookies(cookies []course.Cookie, now time.Time) string {
	var headers strings.Builder
	for _, cookie := range cookies {
		if cookie.Expires > 0 && cookie.Expires <= now.Unix() {
			continue
		}
		issuer := strings.TrimPrefix(cookie.Domain, ".")
		switch issuer {
		case "buct.edu.cn":
			issuer = "course.buct.edu.cn"
		case "course.buct.edu.cn", "portal.buct.edu.cn", "sidportal.buct.edu.cn":
		default:
			continue
		}
		item := http.Cookie{Name: cookie.Name, Value: cookie.Value, Path: cookie.Path, Secure: cookie.Secure, HttpOnly: cookie.HTTPOnly}
		if strings.HasPrefix(cookie.Domain, ".") || cookie.Domain == "buct.edu.cn" {
			item.Domain = strings.TrimPrefix(cookie.Domain, ".")
		}
		if cookie.Expires > 0 {
			item.Expires = time.Unix(cookie.Expires, 0)
		}
		switch cookie.SameSite {
		case "Lax":
			item.SameSite = http.SameSiteLaxMode
		case "Strict":
			item.SameSite = http.SameSiteStrictMode
		case "None":
			item.SameSite = http.SameSiteNoneMode
		}
		if item.Valid() == nil {
			headers.WriteString("https://" + issuer + "/\t" + item.String() + "\n")
		}
	}
	return headers.String()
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
