package main

import (
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"buct-course-local/worker/internal/course"
	"buct-course-local/worker/internal/courseflow"
	"buct-course-local/worker/internal/portable"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type companion struct {
	app                                 fyne.App
	win                                 fyne.Window
	store                               *portable.Store
	mobile                              bool
	status, accountStatus               *widget.Label
	dashboard, tasks, courses, schedule *fyne.Container
	tabs                                *container.AppTabs
	dashboardTab, scheduleTab           *container.TabItem
	dashboardMinute                     int64
	account                             portable.Account
	cookies                             []course.Cookie
	identityCookies                     []course.Cookie
	browserUserAgent                    string
	browserReturn                       func()
	busy                                bool
	taskKind, urgency                   string
	includeDone                         bool
	scheduleDate                        time.Time
	scheduleDayView                     bool
	schedulePrevious, scheduleToday     *widget.Button
	scheduleNext, scheduleMode          *widget.Button
	nextSync                            time.Time
	nextSessionCheck                    time.Time
	stopOnce                            sync.Once
	stopped                             chan struct{}
}

func newCompanion(a fyne.App, w fyne.Window, s *portable.Store, mobile bool) *companion {
	return &companion{app: a, win: w, store: s, mobile: mobile, status: wrap(""), accountStatus: wrap(""), dashboard: container.NewVBox(), tasks: container.NewVBox(),
		courses: container.NewVBox(), schedule: container.NewVBox(), taskKind: "全部", urgency: "全部", stopped: make(chan struct{})}
}

func wrap(text string) *widget.Label {
	label := widget.NewLabel(text)
	label.Wrapping = fyne.TextWrapWord
	return label
}

func scroll(children ...fyne.CanvasObject) *container.Scroll {
	return container.NewVScroll(container.NewVBox(children...))
}

func (c *companion) content() fyne.CanvasObject {
	board := container.NewTabItemWithIcon("待办", theme.CheckButtonIcon(), c.buildTasks())
	classes := container.NewTabItemWithIcon("课程", theme.ListIcon(), c.buildCourses())
	c.scheduleTab = container.NewTabItemWithIcon("课表", theme.CalendarIcon(), c.buildSchedule())
	settings := container.NewTabItemWithIcon("设置", theme.SettingsIcon(), c.buildAccount())
	c.dashboardTab = container.NewTabItemWithIcon("工作台", theme.HomeIcon(), c.buildDashboard(func() { c.tabs.Select(board) }))
	c.tabs = container.NewAppTabs(c.dashboardTab, board, classes, c.scheduleTab, settings)
	if c.mobile {
		c.tabs.SetTabLocation(container.TabLocationBottom)
	}
	c.tabs.OnSelected = func(tab *container.TabItem) {
		c.setStatus("")
		switch tab {
		case c.dashboardTab:
			c.renderDashboard()
		case board:
			c.renderTasks()
		case classes:
			c.renderCourses()
		case c.scheduleTab:
			c.renderSchedule()
		case settings:
			c.updateAccount()
		}
	}
	c.renderTasks()
	c.renderCourses()
	c.renderSchedule()
	c.updateAccount()
	return container.NewBorder(nil, c.status, nil, nil, c.tabs)
}

func (c *companion) setStatus(value string) {
	c.status.SetText(value)
	if value == "" {
		c.status.Hide()
	} else {
		c.status.Show()
	}
}

func (c *companion) start() {
	c.app.Lifecycle().SetOnEnteredForeground(func() {
		fyne.Do(func() {
			if returned := c.browserReturn; returned != nil {
				c.browserReturn = nil
				returned()
			}
			c.tick()
		})
	})
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-c.stopped:
				return
			case <-ticker.C:
				fyne.Do(c.tick)
			}
		}
	}()
}

func (c *companion) tick() {
	select {
	case <-c.stopped:
		return
	default:
	}
	now := time.Now()
	if c.dashboardVisible() && c.dashboardMinute != now.Unix()/60 {
		c.renderDashboard()
	}
	c.checkNotices()
	if !c.hasSchoolSession() || c.busy || c.browserReturn != nil {
		return
	}
	if !now.Before(c.nextSync) {
		c.syncTasks()
	} else if !now.Before(c.nextSessionCheck) {
		c.keepSession()
	}
}

func (c *companion) stop() { c.stopOnce.Do(func() { close(c.stopped) }) }

func (c *companion) checkNotices() {
	if !notificationsEnabled() {
		return
	}
	now := time.Now()
	tasks, taskErr := c.store.Tasks()
	state, scheduleErr := c.store.Schedule()
	notifyTasks := c.store.Setting("notifications", 1) == 1
	var planned map[string]bool
	if c.mobile && taskErr == nil && scheduleErr == nil {
		planned = c.reconcileMobileAlarms(now, tasks, state, notifyTasks)
	}
	if notifyTasks && taskErr == nil {
		for _, item := range tasks {
			remaining := item.Deadline - now.Unix()
			if item.Completed || remaining <= 0 || remaining > 86400 {
				continue
			}
			hours := 24
			if remaining <= 3600 {
				hours = 1
			} else if remaining <= 12*3600 {
				hours = 12
			}
			if fresh, err := c.store.MarkTaskNotice(item, hours); err == nil && fresh {
				if !planned[taskAlarmKey(item, hours)] {
					c.app.SendNotification(fyne.NewNotification(fmt.Sprintf("%d 小时内截止", hours), item.Title))
				}
			}
		}
	}
	if scheduleErr == nil {
		for _, notice := range courseflow.UpcomingNotices(state, now) {
			if notice.At <= now.Unix() {
				if fresh, err := c.store.MarkScheduleNotice(notice.Key, now.Unix()); err == nil && fresh {
					if !planned["schedule:"+notice.Key] {
						c.app.SendNotification(fyne.NewNotification(notice.Title, notice.Body))
					}
				}
			}
		}
	}
}

func (c *companion) run(request course.Request, account portable.Account, message string, done func(course.Result)) {
	if c.busy {
		c.setStatus("有同步正在进行。")
		return
	}
	c.busy = true
	if message != "" {
		c.setStatus(message)
	}
	request.StudentID = account.StudentID
	request.Password = account.Password
	fromBrowser := request.Cookies != nil
	if !fromBrowser && request.Mode != "login" {
		request.Cookies = append([]course.Cookie(nil), c.cookies...)
		if request.UserAgent == "" {
			request.UserAgent = c.browserUserAgent
		}
	}
	go func() {
		result := course.Run(request)
		select {
		case <-c.stopped:
			return
		default:
		}
		fyne.Do(func() {
			select {
			case <-c.stopped:
				return
			default:
			}
			c.busy = false
			if fromBrowser && safeError(result) != "" {
				done(result)
				return
			}
			if result.NewSession {
				c.cookies = nil
				c.identityCookies = nil
				c.browserUserAgent = request.UserAgent
			}
			if fromBrowser {
				c.cookies = request.Cookies
				c.browserUserAgent = request.UserAgent
			}
			if result.NeedsLogin {
				c.cookies = nil
				c.identityCookies = nil
				c.browserUserAgent = ""
				c.updateAccount()
				c.nextSessionCheck = time.Now().Add(25 * time.Minute)
			} else {
				c.cookies = mergeCookies(c.cookies, result.Cookies)
				if hasSchoolBrowser && len(result.IdentityCookies) > 0 {
					c.identityCookies = mergeCookies(c.identityCookies, result.IdentityCookies)
				}
			}
			if result.SessionCheckAt > 0 {
				c.nextSessionCheck = time.Unix(result.SessionCheckAt, 0)
			}
			done(result)
		})
	}()
}

func (c *companion) keepSession() {
	c.nextSessionCheck = time.Now().Add(2 * time.Minute)
	c.run(course.Request{Mode: "session"}, c.account, "", func(result course.Result) {
		if result.NeedsLogin {
			c.setStatus(safeError(result))
		}
	})
}

func mergeCookies(saved, updates []course.Cookie) []course.Cookie {
	all := make(map[[3]string]course.Cookie)
	now := time.Now().Unix()
	for _, items := range [][]course.Cookie{saved, updates} {
		for _, item := range items {
			key := [3]string{item.Name, item.Domain, item.Path}
			if item.Expires > 0 && item.Expires <= now {
				delete(all, key)
			} else {
				all[key] = item
			}
		}
	}
	var result []course.Cookie
	for _, cookie := range all {
		result = append(result, cookie)
	}
	return result
}

func (c *companion) openSchool(raw string) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Host != "course.buct.edu.cn" {
		c.setStatus("学校链接无效。")
		return
	}
	c.openSchoolPage(parsed)
}

func (c *companion) showForm(title string, items []*widget.FormItem, onSave func()) {
	c.showFormWithAlternative(title, items, onSave, nil)
}

func (c *companion) showFormWithAlternative(title string, items []*widget.FormItem, onSave, useBrowser func()) {
	width, height := float32(430), float32(400)
	if c.mobile {
		size := c.win.Canvas().Size()
		width = max(240, min(width, size.Width-34))
		height = max(160, min(height, size.Height-165))
	}
	fields := container.NewVScroll(widget.NewForm(items...))
	fields.SetMinSize(fyne.NewSize(width-30, min(height, float32(55*len(items)))))
	confirm, dismiss := "保存", "取消"
	if useBrowser != nil {
		confirm, dismiss = "解锁", "在网页登录"
	}
	dialog.ShowCustomConfirm(title, confirm, dismiss, fields, func(ok bool) {
		if ok {
			onSave()
		} else if useBrowser != nil {
			useBrowser()
		}
	}, c.win)
}

func safeError(result course.Result) string {
	if result.Error != "" {
		return result.Error
	}
	if result.NeedsLogin {
		return "学校会话已过期，请重新连接账号。"
	}
	return ""
}

func titleDate(raw string) string { return strings.ReplaceAll(raw, "T", " ") }
