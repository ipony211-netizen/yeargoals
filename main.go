package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "image/gif"
	_ "image/jpeg"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/netproxy"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	_ "golang.org/x/image/webp"
)

type appModel struct {
	cfg      Config
	client   *sbClient
	win      *mygo.Window
	c        *ui.Context
	year     *ui.Signal[int]
	goals    *ui.Signal[[]Goal]
	entries  *ui.Signal[[]Entry]
	signedIn *ui.Signal[bool]
	status   *ui.Signal[string]
	page     *ui.Signal[string]
	goalEdit *ui.Signal[bool]
	editing  *ui.Signal[*Goal]
	logGoal  *ui.Signal[*Goal]
	delGoal  *ui.Signal[string]
	progress *ui.Signal[[]goalProgress]
	profile  *ui.Signal[Profile]
	avatar   *ui.Signal[*ui.Bitmap]
	themeID    *ui.Signal[string]
	appearance *ui.Signal[string]
	calMonth   *ui.Signal[int]
	trendGoal  *ui.Signal[string]
	resetOpen  *ui.Signal[bool]
	resetLink  *ui.Signal[string]
	resetPwd   *ui.Signal[string]
	resetInfo   *ui.Signal[string]
	recovery    string
	calHover     *ui.Signal[string]
	calSelected  *ui.Signal[string]
	updateOpen   *ui.Signal[bool]
	updateVer    *ui.Signal[string]
	updateNotes  *ui.Signal[string]
	updateProg   *ui.Signal[float64]
	updateBusy   *ui.Signal[bool]
	updateErr    *ui.Signal[string]
	updateObject *mygo.Update
	menuOpen     *ui.Signal[bool]
}

func newAppModel() *appModel {
	cfg := loadConfig()
	cache := loadCache()
	year := cache.Year
	if year < 2000 || year > 2100 {
		year = time.Now().Year()
	}
	themeIDVal := cfg.Theme
	if themeIDVal == "" {
		themeIDVal = cfg.Profile.Theme
	}
	if themeIDVal == "" {
		themeIDVal = themes[0].ID
	}
	cfg.Theme = themeIDVal
	appearanceVal := cfg.Appearance
	if appearanceVal == "" {
		appearanceVal = cfg.Profile.Appearance
	}
	if appearanceVal == "" {
		appearanceVal = "system"
	}
	cfg.Appearance = appearanceVal

	a := &appModel{
		cfg:      cfg,
		client:   newSBClient(cfg),
		year:     ui.NewSignal(year),
		goals:    ui.NewSignalFunc(cache.Goals, nil),
		entries:  ui.NewSignalFunc(cache.Entries, nil),
		signedIn: ui.NewSignal(cfg.Token != "" && cfg.URL != "" && cfg.AnonKey != ""),
		status:   ui.NewSignal(""),
		page:     ui.NewSignal("board"),
		goalEdit: ui.NewSignal(false),
		editing:  ui.NewSignal[*Goal](nil),
		logGoal:  ui.NewSignal[*Goal](nil),
		delGoal:  ui.NewSignal(""),
		progress: ui.NewSignalFunc([]goalProgress(nil), nil),
		profile:  ui.NewSignal(cfg.Profile),
		avatar:   ui.NewSignal[*ui.Bitmap](nil),
		themeID:    ui.NewSignal(themeIDVal),
		appearance: ui.NewSignal(appearanceVal),
		calMonth:   ui.NewSignal(int(time.Now().Month())),
		trendGoal:  ui.NewSignal(""),
		resetOpen:  ui.NewSignal(false),
		resetLink:  ui.NewSignal(""),
		resetPwd:   ui.NewSignal(""),
		resetInfo:   ui.NewSignal(""),
		calHover:    ui.NewSignal(""),
		calSelected: ui.NewSignal(""),
		updateOpen:  ui.NewSignal(false),
		updateVer:   ui.NewSignal(""),
		updateNotes: ui.NewSignal(""),
		updateProg:  ui.NewSignal(0.0),
		updateBusy:  ui.NewSignal(false),
		updateErr:   ui.NewSignal(""),
		menuOpen:    ui.NewSignal(false),
	}
	a.recompute()
	return a
}

func (a *appModel) applyTheme() {
	if a.c == nil {
		return
	}
	spec := themeByID(a.themeID.Peek())
	switch a.appearance.Peek() {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
		a.c.SetTheme(buildTheme(false, spec))
	case "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
		a.c.SetTheme(buildTheme(true, spec))
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
		a.c.SetThemes(buildTheme(false, spec), buildTheme(true, spec))
	}
}

func (a *appModel) selectAppearance(v string) {
	a.appearance.Set(v)
	a.cfg.Appearance = v
	_ = a.cfg.save()
	a.applyTheme()
	a.saveProfile(func(p *Profile) { p.Appearance = v })
}

func (a *appModel) selectTheme(id string) {
	spec := themeByID(id)
	a.themeID.Set(spec.ID)
	a.cfg.Theme = spec.ID
	_ = a.cfg.save()
	a.applyTheme()
	// Sync the choice to the account as well.
	a.saveProfile(func(p *Profile) { p.Theme = spec.ID })
}

func (a *appModel) recompute() {
	a.progress.Set(progressOf(a.goals.Peek(), a.entries.Peek(), todayStr()))
}

func (a *appModel) setData(goals []Goal, entries []Entry) {
	a.goals.Set(goals)
	a.entries.Set(entries)
	a.recompute()
	_ = saveCache(cacheData{Year: a.year.Peek(), Goals: goals, Entries: entries})
}

func (a *appModel) refresh() {
	if !a.signedIn.Peek() || a.client == nil {
		return
	}
	a.status.Set("同步中…")
	year := a.year.Peek()
	go func() {
		goals, entries, err := a.client.fetchYear(year)
		c := a.c
		if c == nil {
			return
		}
		c.Post(func() {
			if err != nil {
				a.status.Set("同步失败：" + err.Error())
				return
			}
			a.setData(goals, entries)
			a.status.Set("已同步 " + time.Now().Format("15:04"))
			a.loadProfile()
		})
	}()
}

func (a *appModel) changeYear(delta int) {
	next := a.year.Peek() + delta
	if next < 2000 || next > 2100 {
		return
	}
	a.year.Set(next)
	// Show cached data for the new year immediately if available, then sync.
	cache := loadCache()
	if cache.Year == next {
		a.setData(cache.Goals, cache.Entries)
	} else {
		a.setData(nil, nil)
	}
	a.refresh()
}

func displayName(p Profile, email string) string {
	if p.DisplayName != "" {
		return p.DisplayName
	}
	if i := strings.IndexByte(email, '@'); i > 0 {
		return email[:i]
	}
	return "我"
}

func (a *appModel) loadProfile() {
	if a.client == nil || a.cfg.Token == "" {
		return
	}
	go func() {
		p, err := a.client.getUser()
		c := a.c
		if c == nil {
			return
		}
		c.Post(func() {
			if err != nil {
				return
			}
			a.cfg.Profile = p
			a.client.cfg.Profile = p
			_ = a.cfg.save()
			a.profile.Set(p)
			changed := false
			if p.Theme != "" && p.Theme != a.themeID.Peek() {
				a.themeID.Set(themeByID(p.Theme).ID)
				a.cfg.Theme = a.themeID.Peek()
				changed = true
			}
			if p.Appearance != "" && p.Appearance != a.appearance.Peek() {
				a.appearance.Set(p.Appearance)
				a.cfg.Appearance = p.Appearance
				changed = true
			}
			if changed {
				_ = a.cfg.save()
				a.applyTheme()
			}
			a.loadAvatar()
		})
	}()
}

func (a *appModel) loadAvatar() {
	url := a.cfg.Profile.AvatarURL
	if url == "" {
		if a.c != nil {
			a.c.Post(func() { a.avatar.Set(nil) })
		}
		return
	}
	go func() {
		client := &http.Client{Transport: netproxy.Transport(), Timeout: 30 * time.Second}
		resp, err := client.Get(url)
		var bmp *ui.Bitmap
		if err == nil {
			defer resp.Body.Close()
			if resp.StatusCode < 300 {
				var data []byte
				data, err = io.ReadAll(io.LimitReader(resp.Body, 5<<20))
				if err == nil {
					bmp, err = ui.DecodeBitmapScaled(data, 256)
				}
			}
		}
		c := a.c
		if c == nil {
			return
		}
		c.Post(func() { a.avatar.Set(bmp) })
	}()
}

func (a *appModel) saveProfile(mut func(*Profile)) {
	p := a.cfg.Profile
	mut(&p)
	a.status.Set("保存资料中…")
	go func() {
		got, err := a.client.updateProfile(p)
		c := a.c
		if c == nil {
			return
		}
		c.Post(func() {
			if err != nil {
				a.status.Set("保存失败：" + err.Error())
				return
			}
			a.cfg.Profile = got
			a.client.cfg.Profile = got
			_ = a.cfg.save()
			a.profile.Set(got)
			a.loadAvatar()
			a.status.Set("资料已保存")
			c.Toast("资料已更新")
		})
	}()
}

func (a *appModel) pickAvatar() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.win,
			Title:  "选择头像图片",
			Filters: []mygo.FileFilter{{Name: "图片",
				Extensions: []string{"png", "jpg", "jpeg", "webp", "gif"}}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		data, err := os.ReadFile(paths[0])
		c := a.c
		if c == nil {
			return
		}
		if err != nil || len(data) > 5<<20 {
			c.Post(func() { a.status.Set("读取图片失败，或图片超过 5 MB") })
			return
		}
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(paths[0])), ".")
		if ext == "jpeg" {
			ext = "jpg"
		}
		u, err := a.client.uploadAvatar(data, ext)
		if err != nil {
			c.Post(func() { a.status.Set(err.Error()) })
			return
		}
		a.saveProfile(func(p *Profile) {
			p.AvatarURL = u
			p.AvatarEmoji = ""
		})
	}()
}

func (a *appModel) avatarView(size float32) {
	ui.Dynamic(func() {
		p := a.profile.Get()
		bmp := a.avatar.Get()
		if p.AvatarEmoji != "" && bmp == nil {
			ui.Box().Style(
				s.Width(size), s.Height(size), s.Radius(size/2),
				s.Background(s.Palette.Surface),
				s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Text(p.AvatarEmoji).Style(s.FontSize(size * 0.45))
			})
		} else {
			ui.Avatar(displayName(p, a.cfg.Email), bmp).Style(s.Width(size), s.Height(size), s.Radius(size/2))
		}
	})
}

// parseRecoveryToken extracts the Supabase recovery access token from a
// deep link or pasted browser URL (fragment or query, or a bare token).
func parseRecoveryToken(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err == nil && u.Scheme != "" {
		for _, part := range []string{u.Fragment, u.RawQuery} {
			vals, _ := url.ParseQuery(part)
			if t := vals.Get("access_token"); t != "" {
				return t
			}
		}
		return ""
	}
	if strings.Contains(raw, "access_token=") {
		for _, part := range strings.Split(raw, "#") {
			vals, _ := url.ParseQuery(part)
			if t := vals.Get("access_token"); t != "" {
				return t
			}
		}
		return ""
	}
	return raw
}

func (a *appModel) handleOpenURL(raw string) {
	token := parseRecoveryToken(raw)
	if token == "" {
		return
	}
	a.recovery = token
	open := func() {
		a.resetLink.Set(raw)
		a.resetInfo.Set("已收到重置链接，请设置新密码")
		a.resetOpen.Set(true)
	}
	if a.c != nil {
		a.c.Post(open)
	}
}

func (a *appModel) view() {
	a.c = ui.Current()
	a.applyTheme()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Show(a.signedIn, func() { a.mainView() }, func() { a.loginView() })

		ui.Dialog(a.goalEdit, func(panel ui.Element) { a.goalEditor(panel) })
		ui.DialogFor(a.logGoal, func(g *Goal, panel ui.Element) { a.logEditor(g, panel) })
		ui.DialogFor(a.delGoal, func(id string, panel ui.Element) { a.deleteConfirm(id, panel) })
		ui.Dialog(a.resetOpen, func(panel ui.Element) { a.resetPasswordDialog(panel) })
		ui.Dialog(a.updateOpen, func(panel ui.Element) { a.updateDialog(panel) })
	})
}

// ---------- Login / configuration ----------

func (a *appModel) loginView() {
	supaURL := ui.NewSignal(a.cfg.URL)
	anonKey := ui.NewSignal(a.cfg.AnonKey)
	email := ui.NewSignal(a.cfg.Email)
	password := ui.NewSignal("")

	auth := func(signup bool) {
		u := strings.TrimSpace(supaURL.Peek())
		k := strings.TrimSpace(anonKey.Peek())
		mail := strings.TrimSpace(email.Peek())
		pwd := password.Peek()
		if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
			a.status.Set("请填写 Supabase 项目 URL（https://…）")
			return
		}
		if k == "" || mail == "" || pwd == "" {
			a.status.Set("请填写 Anon Key、邮箱和密码")
			return
		}
		a.cfg.URL = u
		a.cfg.AnonKey = k
		_ = a.cfg.save()
		a.client = newSBClient(a.cfg)
		a.status.Set("正在连接…")
		go func() {
			var err error
			if signup {
				err = a.client.signUp(mail, pwd)
			} else {
				err = a.client.signIn(mail, pwd)
			}
			c := a.c
			if c == nil {
				return
			}
			c.Post(func() {
				if err != nil {
					a.status.Set(err.Error())
					return
				}
				a.cfg = a.client.cfg
				a.profile.Set(a.cfg.Profile)
				if a.cfg.Profile.Theme != "" {
					a.themeID.Set(themeByID(a.cfg.Profile.Theme).ID)
					a.cfg.Theme = a.themeID.Peek()
					_ = a.cfg.save()
				}
				if a.cfg.Profile.Appearance != "" {
					a.appearance.Set(a.cfg.Profile.Appearance)
					a.cfg.Appearance = a.appearance.Peek()
					_ = a.cfg.save()
				}
				a.applyTheme()
				a.signedIn.Set(true)
				a.status.Set("已登录")
				a.loadAvatar()
				a.refresh()
			})
		}()
	}

	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center),
		s.Justify(s.Center), s.Padding(24), s.Gap(12),
	).Children(func() {
		ui.Text("年度目标").Style(s.FontSize(30), s.FontWeight(s.Bold))
		ui.Text("设定量化目标，每天记录进度，跨设备同步。").Style(mutedStyle)

		ui.Box().Style(s.Height(8))

		ui.Column().Style(dialogWidth(), s.Padding(20), s.Gap(10),
			s.Background(s.Palette.Surface), s.Radius(12)).Children(func() {
			ui.Text("Supabase 连接").Style(s.FontWeight(s.Bold))
			ui.TextInput(supaURL).Placeholder("https://xxxx.supabase.co").Label("项目 URL")
			ui.TextInput(anonKey).Placeholder("eyJhbGciOi…").Label("Anon Key")
			ui.Text("在 supabase.com 创建项目后，于 Settings → API 获取这两项。").
				Style(s.FontSize(12), mutedStyle)

			ui.Box().Style(s.Height(6))
			ui.TextInput(email).Keyboard(ui.KeyboardEmail).Placeholder("you@example.com").Label("邮箱")
			ui.TextInput(password).OnSubmit(func() { auth(false) }).Placeholder("至少 6 位").Label("密码")

			ui.Text(a.status).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Button("忘记密码？").OnClick(func() {
					a.resetInfo.Set("")
					a.resetOpen.Set(true)
				})
				ui.Box().Style(s.Grow(1))
				ui.Button("注册").OnClick(func() { auth(true) })
				ui.PrimaryButton("登录").OnClick(func() { auth(false) })
			})
		})
	})
}

// ---------- Password reset ----------

func (a *appModel) resetPasswordDialog(panel ui.Element) {
	panel.Label("找回密码")
	email := ui.NewSignal(a.cfg.Email)
	errMsg := ui.NewSignal("")

	send := func() {
		mail := strings.TrimSpace(email.Peek())
		if !strings.Contains(mail, "@") {
			errMsg.Set("请填写注册时使用的邮箱")
			return
		}
		if a.cfg.URL == "" || a.cfg.AnonKey == "" {
			errMsg.Set("请先在登录页填写 Supabase 连接信息")
			return
		}
		a.client = newSBClient(a.cfg)
		a.resetInfo.Set("正在发送重置邮件…")
		errMsg.Set("")
		go func() {
			deepLink, err := a.client.recover(mail)
			c := a.c
			if c == nil {
				return
			}
			c.Post(func() {
				if err != nil {
					a.resetInfo.Set("")
					errMsg.Set(err.Error())
					return
				}
				if deepLink {
					a.resetInfo.Set("已发送。点击邮件里的链接会自动打开本 App，再设置新密码。")
				} else {
					a.resetInfo.Set("已发送。在邮箱点开链接后，复制浏览器地址栏的完整链接，粘贴到下方。")
				}
			})
		}()
	}

	apply := func() {
		rawLink := a.resetLink.Peek()
		if strings.Contains(rawLink, "otp_expired") || strings.Contains(rawLink, "access_denied") {
			errMsg.Set("这条重置链接已失效（过期或被邮箱安全扫描提前访问），请重新点「发送重置邮件」")
			return
		}
		token := parseRecoveryToken(rawLink)
		pwd := strings.TrimSpace(a.resetPwd.Peek())
		if token == "" || len(token) < 20 {
			errMsg.Set("请粘贴邮件里的完整重置链接（或等待链接自动打开 App）")
			return
		}
		if len(pwd) < 6 {
			errMsg.Set("新密码至少需要 6 位")
			return
		}
		errMsg.Set("")
		a.resetInfo.Set("正在设置新密码…")
		go func() {
			err := a.client.updatePasswordWithToken(token, pwd)
			c := a.c
			if c == nil {
				return
			}
			c.Post(func() {
				if err != nil {
					a.resetInfo.Set("")
					errMsg.Set(err.Error())
					return
				}
				a.client.cfg.Token = token
				a.client.cfg.Email = jwtClaim(token, "email")
				if a.client.cfg.Email == "" {
					a.client.cfg.Email = strings.TrimSpace(email.Peek())
				}
				a.client.cfg.UserID = jwtClaim(token, "sub")
				_ = a.client.cfg.save()
				a.cfg = a.client.cfg
				a.profile.Set(a.cfg.Profile)
				a.recovery = ""
				a.resetLink.Set("")
				a.resetPwd.Set("")
				a.resetOpen.Set(false)
				a.signedIn.Set(true)
				a.status.Set("密码已重置")
				a.loadProfile()
				a.refresh()
				c.Toast("密码已重置，已自动登录")
			})
		}()
	}

	ui.Column().Style(wideDialogWidth(), s.Gap(10)).Children(func() {
		ui.Text("找回密码").Style(titleStyle)
		ui.Text("1. 输入注册邮箱，接收 Supabase 发来的重置邮件").Style(s.FontSize(12), mutedStyle)
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.TextInput(email).Keyboard(ui.KeyboardEmail).Placeholder("you@example.com").Label("注册邮箱").
				Style(s.Grow(1), s.MinWidth(180))
			ui.PrimaryButton("发送重置邮件").Style(s.NoShrink(true)).OnClick(send)
		})
		ui.Text(a.resetInfo).Style(s.FontSize(12), mutedStyle)
		ui.Text("2. 点击邮件链接（自动唤起 App），或把链接粘贴到这里，再设新密码").
			Style(s.FontSize(12), mutedStyle)
		ui.TextArea(a.resetLink).Placeholder("粘贴重置链接：yeargoals://… 或 https://…#access_token=…").
			Label("重置链接").Style(s.Height(54))
		ui.TextInput(a.resetPwd).OnSubmit(apply).Placeholder("至少 6 位").Label("新密码")
		ui.Text(errMsg).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button("取消").OnClick(func() { a.resetOpen.Set(false) })
			ui.PrimaryButton("设置新密码").OnClick(apply)
		})
	})
}

// ---------- Main shell ----------

var (
	mutedStyle = s.TextColor(s.Palette.TextMuted)
	cardStyle  = s.Of(s.Padding(14), s.Gap(10), s.Radius(10), s.Background(s.Palette.Surface))
	titleStyle = s.Of(s.FontWeight(s.Bold), s.FontSize(16))
)

func (a *appModel) mainView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		addGoal := func() {
			a.editing.Set(nil)
			a.goalEdit.Set(true)
		}
		var avatarBtn ui.Element
		profileBtn := func() {
			ui.Button("").Label("个人菜单").
				OnClick(func() { a.menuOpen.Set(!a.menuOpen.Peek()) }).
				Ref(&avatarBtn).
				Children(func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						a.avatarView(26)
						ui.Text("▾").Style(s.FontSize(11), mutedStyle)
					})
				})
		}

		// Top bar
		if isMobile() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("年度目标").Style(s.FontSize(18), s.FontWeight(s.Bold))
					ui.Box().Style(s.Grow(1))
					profileBtn()
					ui.PrimaryButton("＋ 目标").OnClick(addGoal)
				})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Button("‹").OnClick(func() { a.changeYear(-1) })
					ui.Textf("%d", a.year).Style(s.FontSize(17), s.FontWeight(s.Bold))
					ui.Button("›").OnClick(func() { a.changeYear(1) })
					ui.Text(a.status).Style(s.FontSize(11), mutedStyle, s.MaxLines(1))
					ui.Box().Style(s.Grow(1))
					ui.Button("同步").OnClick(func() { a.refresh() })
				})
			})
		} else {
			ui.Row().Style(s.Width(s.Fill), s.Padding(12, 16), s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text("年度目标").Style(s.FontSize(19), s.FontWeight(s.Bold))
				ui.Button("‹").OnClick(func() { a.changeYear(-1) })
				ui.Textf("%d", a.year).Style(s.FontSize(18), s.FontWeight(s.Bold), s.Width(56), s.TextAlign(s.Center))
				ui.Button("›").OnClick(func() { a.changeYear(1) })
				ui.Text(a.status).Style(s.FontSize(12), mutedStyle)
				ui.Box().Style(s.Grow(1))
				profileBtn()
				ui.Button("同步").OnClick(func() { a.refresh() })
				ui.PrimaryButton("+ 新增目标").OnClick(addGoal)
			})
		}

		// Avatar popover menu
		ui.Popover(avatarBtn, a.menuOpen, func(panel ui.Element) {
			panel.Style(s.Width(260), s.Padding(10), s.Radius(12))
			a.accountMenu()
		}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 6})

		// Tabs: only the four core views
		tabs := []struct{ Key, Label string }{
			{"board", "目标看板"}, {"calendar", "打卡日历"}, {"trend", "趋势"}, {"summary", "年终总结"},
		}
		ui.Row().Style(s.Width(s.Fill), s.Padding(0, 16), s.Gap(6)).Children(func() {
			for _, t := range tabs {
				item := t
				ui.Button(item.Label).Style(s.Grow(1)).OnClick(func() { a.page.Set(item.Key) })
			}
		})

		ui.Dynamic(func() {
			switch a.page.Get() {
			case "calendar":
				a.calendarView()
			case "trend":
				a.trendView()
			case "summary":
				a.summaryView()
			case "profile":
				a.subPage("个人资料", a.profileView)
			case "theme":
				a.subPage("主题外观", a.themeView)
			case "account":
				a.subPage("账号与安全", a.accountView)
			case "about":
				a.subPage("关于", a.aboutView)
			default:
				a.boardView()
			}
		})
	})
}

func (a *appModel) subPage(title string, build func()) {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(8, 16), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Button("‹ 返回").OnClick(func() { a.page.Set("board") })
			ui.Text(title).Style(s.FontWeight(s.Bold), s.FontSize(15))
		})
		build()
	})
}

func (a *appModel) accountMenu() {
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Padding(6, 6, 10, 6)).Children(func() {
		a.avatarView(44)
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text(func() string {
				return displayName(a.profile.Get(), a.cfg.Email)
			}).Style(s.FontWeight(s.Bold), s.FontSize(15))
			ui.Text(a.cfg.Email).Style(s.FontSize(12), mutedStyle, s.MaxLines(1))
		})
	})
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
	nav := func(label, page string) {
		ui.Button(label).Style(s.Width(s.Fill), s.Padding(9, 10)).
			OnClick(func() {
				a.menuOpen.Set(false)
				a.page.Set(page)
			})
	}
	nav("个人资料", "profile")
	nav("主题外观", "theme")
	nav("账号与安全", "account")
	nav("关于", "about")
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
	ui.Button("退出登录").Style(s.Width(s.Fill), s.Padding(9, 10),
		s.TextColor(s.Palette.Danger)).OnClick(func() {
		a.menuOpen.Set(false)
		a.signOutNow()
	})
	ui.Text("版本 " + mygo.App.Version()).Style(s.FontSize(11), mutedStyle, s.Padding(8, 6, 2, 6))
}

func (a *appModel) signOutNow() {
	a.client.signOut()
	a.cfg = a.client.cfg
	a.signedIn.Set(false)
	a.setData(nil, nil)
	a.page.Set("board")
	a.status.Set("已退出登录")
}

func (a *appModel) boardView() {
	ui.ScrollView().Style(s.Grow(1), s.Padding(16), s.Gap(16)).Children(func() {
		a.overviewCard()
		a.chartCard()
		ui.Text("目标明细").Style(s.FontWeight(s.Bold), s.FontSize(14))
		ui.Dynamic(func() {
			groups := groupedGoals(a.goals.Get())
			if len(groups) == 0 {
				ui.Text("这一年还没有目标，点右上角「+ 新增目标」开始吧。").Style(mutedStyle)
				return
			}
			for _, grp := range groups {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Width(4), s.Height(14), s.Radius(2), s.Background(s.Palette.Accent))
					ui.Text(fmt.Sprintf("%s · %d", grp.Category, len(grp.Goals))).
						Style(s.FontWeight(s.Bold), s.FontSize(14))
				})
				for _, g := range grp.Goals {
					a.goalCard(g)
				}
			}
		})
	})
}

func (a *appModel) overviewCard() {
	sum := ui.NewMemoFunc(func() yearSummary {
		return summaryOf(a.goals.Get(), a.entries.Get(), todayStr())
	}, nil)

	ui.Column().Style(cardStyle).Children(func() {
		ui.Text(func() string {
			v := sum.Get()
			return fmt.Sprintf("%d 个目标  ·  已完成 %d 个  ·  平均完成率 %.0f%%",
				v.Total, v.Completed, v.AvgPercent)
		}).Style(titleStyle)
		ui.ProgressBar(func() float64 {
			return sum.Get().AvgPercent / 100
		}).Style(s.Height(10), s.Radius(5))
	})
}

func (a *appModel) chartCard() {
	ui.Dynamic(func() {
		ps := a.progress.Get()
		if len(ps) == 0 {
			return
		}
		labels := make([]string, len(ps))
		values := make([]float64, len(ps))
		for i, p := range ps {
			t := p.Goal.Title
			if len([]rune(t)) > 8 {
				t = string([]rune(t)[:8]) + "…"
			}
			labels[i] = t
			values[i] = math.Min(p.Percent, 150)
		}
		x := chart.NewBand(labels...).Padding(0.35, 0.1)
		hi := 100.0
		for _, v := range values {
			if v > hi {
				hi = v
			}
		}
		y := chart.NewLinear(0, hi).Nice(4)
		ticks := y.Ticks(4)

		ui.Column().Style(cardStyle).Children(func() {
			ui.Text("各目标完成率").Style(titleStyle)
			chart.Plot(chart.Axes{Left: ticks, Bottom: x.Ticks(), Gap: 6}, func(area ui.Element) {
				area.Draw(func(p *ui.Painter, r ui.Rect) {
					for _, tk := range ticks {
						py := chart.Y(r, tk.At)
						p.Line(r.X, py, r.X+r.W, py, 1, p.Theme().Border)
					}
				})
				for i, v := range values {
					chart.Rect(x.Band(i), y.Span(0, v)).
						Style(s.Radius(4), s.Background(s.Palette.Accent)).
						Tooltip(fmt.Sprintf("%s: %.1f%%", ps[i].Goal.Title, ps[i].Percent))
					chart.Anchor(x.At(i), y.At(v), s.Center, s.End, func() {
						ui.Text(fmt.Sprintf("%.0f%%", ps[i].Percent)).
							Style(s.NoWrap(true), s.FontSize(11), s.Padding(0, 0, 4, 0))
					})
				}
			}).Label("各目标完成率").Style(s.Height(200))
		})
	})
}

func (a *appModel) goalCard(g Goal) {
	done := ui.NewMemo(func() float64 { return sumForGoal(a.entries.Get(), g.ID) })
	pct := ui.NewMemo(func() float64 {
		if g.Target <= 0 {
			return 0
		}
		return done.Get() / g.Target * 100
	})

	ui.Column().Style(cardStyle).Children(func() {
		if isMobile() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(g.Title).Style(titleStyle)
				ui.Box().Style(s.Grow(1))
				ui.Text(func() string { return fmt.Sprintf("%.0f%%", pct.Get()) }).
					Style(s.TextColor(s.Palette.Accent), s.FontWeight(s.Bold))
			})
			ui.Text(func() string {
				return fmt.Sprintf("%s / %s %s", fmtNum(done.Get()), fmtNum(g.Target), g.Unit)
			}).Style(s.FontSize(12), mutedStyle)
			ui.ProgressBar(func() float64 { return pct.Get() / 100 }).Style(s.Height(8), s.Radius(4))
			ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				ui.PrimaryButton("今日记录").Style(s.Grow(1)).OnClick(func() { a.logGoal.Set(&g) })
				ui.Button("编辑").Style(s.Grow(1)).OnClick(func() {
					a.editing.Set(&g)
					a.goalEdit.Set(true)
				})
				ui.Button("删除").OnClick(func() { a.delGoal.Set(g.ID) })
			})
		} else {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(g.Title).Style(titleStyle)
				ui.Box().Style(s.Grow(1))
				ui.Text(func() string {
					return fmt.Sprintf("%s / %s %s  ·  %.0f%%",
						fmtNum(done.Get()), fmtNum(g.Target), g.Unit, pct.Get())
				}).Style(mutedStyle)
				ui.PrimaryButton("今日记录").OnClick(func() { a.logGoal.Set(&g) })
				ui.Button("编辑").OnClick(func() {
					a.editing.Set(&g)
					a.goalEdit.Set(true)
				})
				ui.Button("删除").OnClick(func() { a.delGoal.Set(g.ID) })
			})
			ui.ProgressBar(func() float64 { return pct.Get() / 100 }).Style(s.Height(8), s.Radius(4))
		}
		ui.Show(func() bool { return g.Note != "" }, func() {
			ui.Text(g.Note).Style(s.FontSize(12), mutedStyle)
		})
	})
}

func sumForGoal(entries []Entry, goalID string) float64 {
	var total float64
	for _, e := range entries {
		if e.GoalID == goalID {
			total += e.Amount
		}
	}
	return total
}

// ---------- Dialogs ----------

func (a *appModel) goalEditor(panel ui.Element) {
	panel.Label("编辑目标")
	g := a.editing.Peek()
	title := ui.NewSignal("")
	target := ui.NewSignal("")
	unit := ui.NewSignal("")
	note := ui.NewSignal("")
	cat := ui.NewSignal(initialCategory(g))
	isNew := g == nil
	if g != nil {
		title.Set(g.Title)
		target.Set(fmtNum(g.Target))
		unit.Set(g.Unit)
		note.Set(g.Note)
	}
	errMsg := ui.NewSignal("")

	save := func() {
		name := strings.TrimSpace(title.Peek())
		t, err := strconv.ParseFloat(strings.TrimSpace(target.Peek()), 64)
		if name == "" || err != nil || t <= 0 {
			errMsg.Set("请填写目标名称和大于 0 的目标数值")
			return
		}
		ng := Goal{
			UserID: a.cfg.UserID, Year: a.year.Peek(),
			Title: name, Target: t, Category: cat.Peek(),
			Unit: strings.TrimSpace(unit.Peek()), Note: strings.TrimSpace(note.Peek()),
		}
		if g != nil {
			ng.ID = g.ID
			ng.CreatedAt = g.CreatedAt
		}
		a.status.Set("保存中…")
		go func() {
			var result Goal
			var e error
			if isNew {
				result, e = a.client.createGoal(ng)
			} else {
				e = a.client.updateGoal(ng)
				result = ng
			}
			c := a.c
			if c == nil {
				return
			}
			c.Post(func() {
				if e != nil {
					a.status.Set("保存失败：" + e.Error())
					errMsg.Set(e.Error())
					return
				}
				goals := append([]Goal(nil), a.goals.Peek()...)
				found := false
				for i, old := range goals {
					if old.ID == result.ID {
						goals[i] = result
						found = true
					}
				}
				if !found {
					goals = append(goals, result)
				}
				a.setData(goals, a.entries.Peek())
				a.goalEdit.Set(false)
				if categoryColumnMissing {
					a.status.Set("已保存（提示：请在 Supabase 执行 migration-categories.sql 启用分类）")
				} else {
					a.status.Set("已保存")
				}
				if c != nil {
					c.Toast("已保存")
				}
			})
		}()
	}

	ui.Column().Style(dialogWidth(), s.Gap(10)).Children(func() {
		ui.Text(func() string {
			if isNew {
				return fmt.Sprintf("新增 %d 年目标", a.year.Peek())
			}
			return "编辑目标"
		}).Style(titleStyle)
		ui.TextInput(title).Placeholder("例如：读书").Label("目标名称")
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.TextInput(target).Keyboard(ui.KeyboardDecimal).Placeholder("例如：24").Label("目标数值").
				Style(s.Grow(1), s.MinWidth(120))
			ui.TextInput(unit).Placeholder("本 / 公里 / 次").Label("单位").
				Style(s.Width(150), s.NoShrink(true))
		})
		ui.Text("分类").Style(s.FontSize(12), mutedStyle)
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			for i := 0; i < len(categories); i += 3 {
				ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					for _, c := range categories[i:min(i+3, len(categories))] {
						kind := c
						ui.Button(kind).Style(s.Grow(1), s.Padding(6, 8), s.Radius(6),
							s.When(func() bool { return cat.Get() == kind },
								s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))).
							OnClick(func() { cat.Set(kind) })
					}
				})
			}
		})
		ui.TextArea(note).Placeholder("备注（可选）").Label("备注").Style(s.Height(60))
		ui.Text(errMsg).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button("取消").OnClick(func() { a.goalEdit.Set(false) })
			ui.PrimaryButton("保存").OnClick(save)
		})
	})
}

func (a *appModel) logEditor(g *Goal, panel ui.Element) {
	panel.Label("记录进度")
	day := todayStr()
	totalBefore := sumForGoal(a.entries.Peek(), g.ID)
	todayExisting := amountFor(a.entries.Peek(), g.ID, day)
	total := ui.NewSignal(fmtNum(totalBefore))
	errMsg := ui.NewSignal("")

	// applyTotal takes the new cumulative total and converts the difference
	// into today's entry, so the same day can be updated without a 409.
	applyTotal := func(newTotal float64) {
		newToday := newTodayAmount(totalBefore, todayExisting, newTotal)
		if newToday < -0.0001 {
			errMsg.Set("累计总数不能小于已经记录的数量")
			return
		}
		a.status.Set("同步中…")
		go func() {
			e := a.client.setEntry(g.ID, day, newToday)
			c := a.c
			if c == nil {
				return
			}
			c.Post(func() {
				if e != nil {
					a.status.Set("保存失败：" + e.Error())
					errMsg.Set(e.Error())
					return
				}
				entries := make([]Entry, 0, len(a.entries.Peek())+1)
				for _, old := range a.entries.Peek() {
					if !(old.GoalID == g.ID && old.Day == day) {
						entries = append(entries, old)
					}
				}
				if newToday > 0 {
					entries = append(entries, Entry{
						UserID: a.cfg.UserID, GoalID: g.ID, Day: day, Amount: newToday,
					})
				}
				a.setData(a.goals.Peek(), entries)
				a.logGoal.Set(nil)
				a.status.Set("已记录")
				c.Toast("进度已更新")
			})
		}()
	}

	save := func() {
		v, err := strconv.ParseFloat(strings.TrimSpace(total.Peek()), 64)
		if err != nil || v < 0 {
			errMsg.Set("请输入大于或等于 0 的数字")
			return
		}
		applyTotal(v)
	}

	ui.Column().Style(dialogWidth(), s.Gap(10)).Children(func() {
		ui.Text("记录进度 · " + g.Title).Style(titleStyle)
		ui.Text(func() string {
			return fmt.Sprintf("目标 %s %s  ·  当前累计 %s %s",
				fmtNum(g.Target), g.Unit, fmtNum(totalBefore), g.Unit)
		}).Style(mutedStyle)
		ui.TextInput(total).Keyboard(ui.KeyboardDecimal).OnSubmit(save).
			Placeholder(fmt.Sprintf("累计到今天一共多少（如 %s）", fmtNum(totalBefore+1))).
			Label("累计总数")
		ui.Text("填累计总数就行，系统会自动算出今天新增了多少。").
			Style(s.FontSize(12), mutedStyle)
		ui.Text(errMsg).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Button(fmt.Sprintf("＋1 %s", g.Unit)).OnClick(func() { applyTotal(totalBefore + 1) })
			ui.Button(fmt.Sprintf("＋5 %s", g.Unit)).OnClick(func() { applyTotal(totalBefore + 5) })
			ui.Box().Style(s.Grow(1))
			if todayExisting > 0 {
				ui.Button("撤销今天").OnClick(func() { applyTotal(totalBefore - todayExisting) })
			}
			ui.PrimaryButton("保存").OnClick(save)
		})
	})
}

func (a *appModel) deleteConfirm(id string, panel ui.Element) {
	panel.Label("删除目标")
	var g *Goal
	for _, item := range a.goals.Peek() {
		if item.ID == id {
			cp := item
			g = &cp
			break
		}
	}
	if g == nil {
		a.delGoal.Set("")
		return
	}
	ui.Column().Style(dialogWidth(), s.Gap(12)).Children(func() {
		ui.Text("删除目标").Style(titleStyle)
		ui.Text(fmt.Sprintf("确定删除「%s」吗？该目标的所有每日记录也会一并删除，无法恢复。", g.Title))
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button("取消").OnClick(func() { a.delGoal.Set("") })
			ui.Button("删除").Style(s.TextColor(s.Palette.Danger)).OnClick(func() {
				a.delGoal.Set("")
				go func() {
					e := a.client.deleteGoal(id)
					c := a.c
					if c == nil {
						return
					}
					c.Post(func() {
						if e != nil {
							a.status.Set("删除失败：" + e.Error())
							return
						}
						goals := make([]Goal, 0)
						for _, old := range a.goals.Peek() {
							if old.ID != id {
								goals = append(goals, old)
							}
						}
						entries := make([]Entry, 0)
						for _, old := range a.entries.Peek() {
							if old.GoalID != id {
								entries = append(entries, old)
							}
						}
						a.setData(goals, entries)
						a.status.Set("已删除")
					})
				}()
			})
		})
	})
}

// ---------- Check-in calendar ----------

func (a *appModel) shiftMonth(d int) {
	m := a.calMonth.Peek() + d
	y := a.year.Peek()
	if m < 1 {
		m = 12
		y--
	} else if m > 12 {
		m = 1
		y++
	}
	if y < 2000 || y > 2100 {
		return
	}
	a.calMonth.Set(m)
	if y != a.year.Peek() {
		a.year.Set(y)
		a.refresh()
	}
}

func (a *appModel) calendarView() {
	ui.ScrollView().Style(s.Grow(1), s.Padding(16), s.Gap(14)).Children(func() {
		// Month grid: intensity color + inline summary of check-ins.
		ui.Dynamic(func() {
			year := a.year.Get()
			month := a.calMonth.Get()
			entries := a.entries.Get()
			goals := a.goals.Get()
			prefix := fmt.Sprintf("%04d-%02d", year, month)
			monthDays, _ := checkinDays(entries, prefix)
			yearDays, _ := checkinDays(entries, fmt.Sprintf("%04d-", year))

			maxDay := 1.0
			for _, e := range entries {
				if strings.HasPrefix(e.Day, prefix) {
					if v := dailyTotal(entries, e.Day); v > maxDay {
						maxDay = v
					}
				}
			}

			ui.Column().Style(cardStyle).Children(func() {
				if isMobile() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Button("‹").OnClick(func() { a.shiftMonth(-1) })
						ui.Text(fmt.Sprintf("%d 年 %d 月", year, month)).Style(titleStyle)
						ui.Button("›").OnClick(func() { a.shiftMonth(1) })
						ui.Box().Style(s.Grow(1))
					})
					ui.Text(fmt.Sprintf("本月打卡 %d 天 · 全年打卡 %d 天", monthDays, yearDays)).
						Style(s.FontSize(12), mutedStyle)
				} else {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
						ui.Button("‹").OnClick(func() { a.shiftMonth(-1) })
						ui.Text(fmt.Sprintf("%d 年 %d 月", year, month)).Style(titleStyle)
						ui.Button("›").OnClick(func() { a.shiftMonth(1) })
						ui.Box().Style(s.Grow(1))
						ui.Text(fmt.Sprintf("本月打卡 %d 天 · 全年打卡 %d 天", monthDays, yearDays)).
							Style(mutedStyle)
					})
				}
				ui.Text("颜色深浅代表当天打卡强度；格子里显示当天完成的项目与数值，悬停或点击日期可在下方看完整明细。").
					Style(s.FontSize(12), mutedStyle)
				ui.Box().Style(s.Height(4))
				ui.Row().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					for _, w := range []string{"一", "二", "三", "四", "五", "六", "日"} {
						ui.Text(w).Style(s.Grow(1), s.TextAlign(s.Center), s.FontSize(12), mutedStyle)
					}
				})
				first := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
				offset := (int(first.Weekday()) + 6) % 7
				days := time.Date(year, time.Month(month+1), 0, 0, 0, 0, 0, time.UTC).Day()
				cells := ((offset + days + 6) / 7) * 7
				for start := 0; start < cells; start += 7 {
					ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Padding(0, 0, 4, 0)).Children(func() {
						for i := 0; i < 7; i++ {
							dayNum := start + i - offset + 1
							cellH := float32(76)
							if isMobile() {
								cellH = 62
							}
							if dayNum < 1 || dayNum > days {
								ui.Box().Style(s.Grow(1), s.Height(cellH))
								continue
							}
							dayStr := fmt.Sprintf("%s-%02d", prefix, dayNum)
							v := dailyTotal(entries, dayStr)
							brief := dayBrief(entries, goals, dayStr)
							bg := s.Palette.Surface
							fg := s.Palette.Text
							if v > 0 {
								ratio := v / maxDay
								switch {
								case ratio > 0.7:
									bg = s.Palette.Accent
									fg = s.Palette.AccentText
								case ratio > 0.35:
									bg = s.Palette.Accent.Alpha(0.6)
								default:
									bg = s.Palette.Accent.Alpha(0.28)
								}
							}
							pad := float32(6)
							if isMobile() {
								pad = 3
							}
							ui.Box().Style(s.Grow(1), s.Height(cellH), s.Radius(6), s.Padding(pad),
								s.Background(bg), s.Gap(2), s.Align(s.Start), s.Justify(s.Start),
								s.When(func() bool { return a.calSelected.Get() == dayStr },
									s.BorderWidth(2), s.BorderColor(s.Palette.Accent))).
								Tooltip(dayStr + "：" + brief).
								OnHover(func(in bool) {
									if in {
										a.calHover.Set(dayStr)
									} else if a.calHover.Peek() == dayStr {
										a.calHover.Set("")
									}
								}).
								OnClick(func() {
									if a.calSelected.Peek() == dayStr {
										a.calSelected.Set("")
									} else {
										a.calSelected.Set(dayStr)
									}
								}).
								Children(func() {
									ui.Text(strconv.Itoa(dayNum)).Style(
										s.TextColor(fg), s.FontSize(13), s.FontWeight(s.Bold))
									if brief != "" {
										lines := 3
										if isMobile() {
											lines = 2
										}
										ui.Text(brief).Style(
											s.TextColor(fg), s.FontSize(10), s.MaxLines(lines))
									}
								})
						}
					})
				}
			})
		})

		// Detail card: follows hovered date, or a clicked/pinned date, else today.
		ui.Dynamic(func() {
			day := a.calSelected.Get()
			if day == "" {
				day = a.calHover.Get()
			}
			if day == "" {
				day = todayStr()
			}
			entries := a.entries.Get()
			goals := a.goals.Get()
			list := entriesOfDay(entries, day)

			ui.Column().Style(cardStyle).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
					ui.Text(day + " 打卡明细").Style(titleStyle)
					ui.Box().Style(s.Grow(1))
					if a.calSelected.Get() != "" {
						ui.Button("取消选中").OnClick(func() { a.calSelected.Set("") })
					}
				})
				ui.Text("悬停日期查看当天明细，点击可固定显示。").Style(s.FontSize(12), mutedStyle)
				if len(list) == 0 {
					ui.Text("这一天没有打卡记录。").Style(mutedStyle)
					return
				}
				for _, e := range list {
					g, ok := goalByID(goals, e.GoalID)
					name, unit := "已删除的目标", ""
					if ok {
						name, unit = g.Title, g.Unit
					}
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
						s.Padding(4, 0)).Children(func() {
						ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(s.Palette.Accent))
						ui.Text(name)
						ui.Box().Style(s.Grow(1))
						ui.Text(fmt.Sprintf("%s %s", fmtNum(e.Amount), unit)).
							Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
					})
				}
			})
		})
	})
}

// ---------- Trend ----------

func (a *appModel) trendView() {
	ui.ScrollView().Style(s.Grow(1), s.Padding(16), s.Gap(14)).Children(func() {
		ui.Dynamic(func() {
			goals := a.goals.Get()
			entries := a.entries.Get()
			year := a.year.Get()
			if len(goals) == 0 {
				ui.Text("还没有目标，先去「目标看板」添加一个吧。").Style(mutedStyle)
				return
			}
			var chosen *Goal
			for i := range goals {
				if goals[i].ID == a.trendGoal.Get() {
					chosen = &goals[i]
					break
				}
			}
			if chosen == nil {
				for i := range goals {
					if strings.Contains(goals[i].Title, "读") || strings.Contains(goals[i].Title, "书") {
						chosen = &goals[i]
						break
					}
				}
				if chosen == nil {
					chosen = &goals[0]
				}
			}
			pts := monthlySeries(year, chosen.ID, entries)

			ui.Column().Style(cardStyle).Children(func() {
				ui.Text("趋势 · " + chosen.Title).Style(titleStyle)
				ui.Text(fmt.Sprintf("年度累计 %s %s  ·  目标 %s %s",
					fmtNum(pts[11].Cum), chosen.Unit, fmtNum(chosen.Target), chosen.Unit)).
					Style(mutedStyle)
				ui.Row().Style(s.Gap(6)).Children(func() {
					for i := range goals {
						g := goals[i]
						ui.Button(g.Title).Style(s.Padding(6, 10), s.Radius(6),
							s.When(func() bool { return g.ID == chosen.ID },
								s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))).
							OnClick(func() { a.trendGoal.Set(g.ID) })
					}
				})
			})

			labels := make([]string, 12)
			xs := make([]float32, 12)
			ys := make([]float32, 12)
			hi := 1.0
			for i, p := range pts {
				labels[i] = p.Label
				if p.Cum > hi {
					hi = p.Cum
				}
			}
			x := chart.NewBand(labels...).Padding(0.3, 0.15)
			y := chart.NewLinear(0, hi).Nice(4)
			ticks := y.Ticks(4)
			for i, p := range pts {
				xs[i] = x.At(i)
				ys[i] = y.At(p.Cum)
			}

			ui.Column().Style(cardStyle).Children(func() {
				ui.Text("月度新增（浅色柱）与累计曲线（" + chosen.Unit + "）").Style(titleStyle)
				chart.Plot(chart.Axes{Left: ticks, Bottom: x.Ticks(), Gap: 6}, func(area ui.Element) {
					area.Draw(func(p *ui.Painter, r ui.Rect) {
						for _, tk := range ticks {
							py := chart.Y(r, tk.At)
							p.Line(r.X, py, r.X+r.W, py, 1, p.Theme().Border)
						}
						p.FillPath(chart.Area(r, xs, nil, ys, chart.CurveMonotone),
							p.Theme().Accent.Alpha(0.15))
						p.StrokePath(chart.Line(r, xs, ys, chart.CurveMonotone), 2, p.Theme().Accent)
					})
					for i, pt := range pts {
						chart.Rect(x.Band(i), y.Span(0, pt.Added)).
							Style(s.Radius(3), s.Background(s.Palette.Accent.Alpha(0.3))).
							Tooltip(fmt.Sprintf("%s 新增 %s %s，累计 %s %s", pt.Label,
								fmtNum(pt.Added), chosen.Unit, fmtNum(pt.Cum), chosen.Unit))
					}
				}).Label(chosen.Title + " 趋势").Style(s.Height(220))
			})
		})
	})
}

// ---------- Year-end summary ----------

func (a *appModel) summaryView() {
	ui.ScrollView().Style(s.Grow(1), s.Padding(16), s.Gap(14)).Children(func() {
		ui.Dynamic(func() {
			y := a.year.Get()
			sum := summaryOf(a.goals.Get(), a.entries.Get(), todayStr())
			ui.Column().Style(cardStyle).Children(func() {
				ui.Text(fmt.Sprintf("%d 年度总结", y)).Style(s.FontSize(20), s.FontWeight(s.Bold))
				ui.Text(func() string {
					return fmt.Sprintf("目标 %d 个  ·  已完成 %d 个  ·  未完成 %d 个  ·  平均完成率 %.0f%%",
						sum.Total, sum.Completed, sum.Total-sum.Completed, sum.AvgPercent)
				}).Style(titleStyle)
				ui.ProgressBar(sum.AvgPercent / 100).Style(s.Height(10), s.Radius(5))
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Button(fmt.Sprintf("把 %d 年目标复制到 %d 年", y, y+1)).OnClick(func() {
						a.copyToNext()
					})
					ui.Button(fmt.Sprintf("切换到 %d 年", y+1)).OnClick(func() {
						a.changeYear(1)
						a.page.Set("board")
					})
				})
			})

			if len(sum.Progress) == 0 {
				ui.Text("这一年还没有目标。").Style(mutedStyle)
				return
			}
			ui.Text("逐项结果").Style(s.FontWeight(s.Bold), s.FontSize(14))
			for _, p := range sum.Progress {
				ui.Column().Style(cardStyle).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						status := "未完成"
						if p.Complete {
							status = "已完成 ✓"
						}
						ui.Text(p.Goal.Title).Style(titleStyle)
						ui.Box().Style(s.Grow(1))
						ui.Text(fmt.Sprintf("%s / %s %s  ·  %.0f%%  ·  %s",
							fmtNum(p.Done), fmtNum(p.Goal.Target), p.Goal.Unit, p.Percent, status)).
							Style(s.TextColor(func() s.Color {
								if p.Complete {
									return s.Palette.Success
								}
								return s.Palette.TextMuted
							}()))
					})
					ui.ProgressBar(math.Min(p.Percent, 100) / 100).Style(s.Height(6), s.Radius(3))
				})
			}
		})
	})
}

func (a *appModel) copyToNext() {
	from, to := a.year.Peek(), a.year.Peek()+1
	a.status.Set("复制中…")
	go func() {
		created, err := a.client.copyGoals(from, to)
		c := a.c
		if c == nil {
			return
		}
		c.Post(func() {
			if err != nil {
				a.status.Set("复制失败：" + err.Error())
				return
			}
			a.year.Set(to)
			a.setData(created, nil)
			a.page.Set("board")
			a.status.Set(fmt.Sprintf("已复制 %d 个目标到 %d 年", len(created), to))
			c.Toast(fmt.Sprintf("已复制 %d 个目标到 %d 年", len(created), to))
		})
	}()
}

// ---------- Themes ----------

func (a *appModel) themeView() {
	ui.ScrollView().Style(s.Grow(1), s.Padding(16), s.Gap(14)).Children(func() {
		ui.Column().Style(cardStyle).Children(func() {
			ui.Text("配色主题").Style(titleStyle)
			ui.Text("点击任意主题即可切换整个界面（进度条、柱状图、按钮等），选择会随账号同步。").
				Style(s.FontSize(12), mutedStyle)
		})

		ui.Column().Style(cardStyle).Children(func() {
			ui.Text("外观模式").Style(titleStyle)
			ui.Row().Style(s.Gap(8)).Children(func() {
				for _, mode := range []struct{ ID, Label string }{
					{"system", "跟随系统"}, {"light", "浅色"}, {"dark", "深色"},
				} {
					m := mode
					ui.Button(m.Label).Style(s.Padding(8, 14),
						s.When(func() bool { return a.appearance.Get() == m.ID },
							s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))).
						OnClick(func() { a.selectAppearance(m.ID) })
				}
			})
		})

		ui.Text("选择一套主题").Style(s.FontWeight(s.Bold), s.FontSize(14))
		for _, th := range themes {
			spec := th
			ui.Button("").Label(spec.Name).OnClick(func() { a.selectTheme(spec.ID) }).
				Style(cardStyle, s.When(func() bool { return a.themeID.Get() == spec.ID },
					s.BorderWidth(2), s.BorderColor(s.Palette.Accent))).
				Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
						ui.Box().Style(s.Width(32), s.Height(32), s.Radius(16), s.Background(spec.Accent))
						ui.Column().Style(s.Gap(2)).Children(func() {
							ui.Text(spec.Name).Style(s.FontWeight(s.Bold))
							ui.Text(spec.Description).Style(s.FontSize(12), mutedStyle)
						})
						ui.Box().Style(s.Grow(1))
						if !isMobile() {
							ui.Box().Style(s.Width(100), s.Height(8), s.Radius(4),
								s.Background(spec.Accent.Alpha(0.25))).Children(func() {
								ui.Box().Style(s.Width(65), s.Height(8), s.Radius(4), s.Background(spec.Accent))
							})
						}
						ui.Text(func() string {
							if a.themeID.Get() == spec.ID {
								return "✓ 使用中"
							}
							return ""
						}).Style(s.TextColor(spec.Accent), s.FontSize(12), s.NoWrap(true))
					})
				})
		}
	})
}

// ---------- Profile ----------

var avatarPresets = []string{"🌱", "🚀", "📚", "🎯", "💪", "☀️", "🌙", "🎨"}

func (a *appModel) profileView() {
	nick := ui.NewSignal(a.cfg.Profile.DisplayName)

	ui.ScrollView().Style(s.Grow(1), s.Padding(16), s.Gap(14)).Children(func() {
		ui.Column().Style(cardStyle).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Align(s.Center)).Children(func() {
				a.avatarView(64)
				ui.Column().Style(s.Gap(4)).Children(func() {
					ui.Text(func() string {
						return displayName(a.profile.Get(), a.cfg.Email)
					}).Style(s.FontSize(20), s.FontWeight(s.Bold))
					ui.Text(a.cfg.Email).Style(mutedStyle)
				})
			})
		})

		ui.Column().Style(cardStyle).Children(func() {
			ui.Text("修改昵称").Style(titleStyle)
			ui.Text("昵称会跟着账号同步，在所有设备上显示。").Style(s.FontSize(12), mutedStyle)
			saveNick := func() {
				name := strings.TrimSpace(nick.Peek())
				if name == "" {
					a.status.Set("昵称不能为空")
					return
				}
				a.saveProfile(func(p *Profile) { p.DisplayName = name })
			}
			if isMobile() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.TextInput(nick).Placeholder("你的昵称").Label("昵称").Style(s.Width(s.Fill))
					ui.PrimaryButton("保存昵称").OnClick(saveNick)
				})
			} else {
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.TextInput(nick).Placeholder("你的昵称").Label("昵称").
						Style(s.Grow(1), s.MinWidth(240))
					ui.PrimaryButton("保存昵称").Style(s.NoShrink(true)).OnClick(saveNick)
				})
			}
		})

		ui.Column().Style(cardStyle).Children(func() {
			ui.Text("头像").Style(titleStyle)
			ui.Text("选一个预设图案，或上传自己的照片（自动同步）").Style(s.FontSize(12), mutedStyle)
			step := len(avatarPresets)
			if isMobile() {
				step = 4
			}
			ui.Column().Style(s.Gap(6)).Children(func() {
				for i := 0; i < len(avatarPresets); i += step {
					ui.Row().Style(s.Gap(6)).Children(func() {
						for _, e := range avatarPresets[i:min(i+step, len(avatarPresets))] {
							emoji := e
							ui.Button(emoji).Style(s.Grow(1)).OnClick(func() {
								a.saveProfile(func(p *Profile) {
									p.AvatarEmoji = emoji
									p.AvatarURL = ""
								})
							})
						}
					})
				}
			})
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.PrimaryButton("上传图片…").OnClick(func() { a.pickAvatar() })
				ui.Button("恢复默认头像").OnClick(func() {
					a.saveProfile(func(p *Profile) {
						p.AvatarEmoji = ""
						p.AvatarURL = ""
					})
				})
			})
		})
	})
}

// ---------- Account ----------

func (a *appModel) accountView() {
	ui.Column().Style(s.Grow(1), s.Padding(16), s.Gap(14)).Children(func() {
		ui.Column().Style(cardStyle).Children(func() {
			ui.Text("账号与同步").Style(titleStyle)
			ui.Text(func() string {
				return "当前账号：" + a.cfg.Email
			})
			ui.Text(func() string {
				return "Supabase：" + a.cfg.URL
			}).Style(mutedStyle)
			ui.Text(a.status).Style(mutedStyle)
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.PrimaryButton("立即同步").OnClick(func() { a.refresh() })
				ui.Button("退出登录").OnClick(func() { a.signOutNow() })
			})
		})

		ui.Column().Style(cardStyle).Children(func() {
			cur := ui.NewSignal("")
			next := ui.NewSignal("")
			confirm := ui.NewSignal("")
			msg := ui.NewSignal("")

			change := func() {
				if len(next.Peek()) < 6 {
					msg.Set("新密码至少需要 6 位")
					return
				}
				if next.Peek() != confirm.Peek() {
					msg.Set("两次输入的新密码不一致")
					return
				}
				msg.Set("")
				a.status.Set("正在修改密码…")
				go func() {
					err := a.client.changePassword(a.cfg.Email, cur.Peek(), next.Peek())
					c := a.c
					if c == nil {
						return
					}
					c.Post(func() {
						if err != nil {
							a.status.Set("")
							msg.Set(err.Error())
							return
						}
						cur.Set("")
						next.Set("")
						confirm.Set("")
						a.status.Set("密码已修改")
						c.Toast("密码已修改")
					})
				}()
			}

			ui.Text("修改密码").Style(titleStyle)
			ui.TextInput(cur).Placeholder("当前密码").Label("当前密码")
			ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.TextInput(next).Placeholder("至少 6 位").Label("新密码").Style(s.Grow(1), s.MinWidth(140))
				ui.TextInput(confirm).Placeholder("再输入一次").Label("确认新密码").Style(s.Grow(1), s.MinWidth(140))
			})
			ui.Text(msg).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.PrimaryButton("保存新密码").OnClick(change)
				ui.Button("忘记当前密码？").OnClick(func() {
					a.resetInfo.Set("")
					a.resetOpen.Set(true)
				})
			})
		})
	})
}

// ---------- About & auto-update ----------

func (a *appModel) checkForUpdates(manual bool) {
	if !mygo.Updater.Enabled() {
		if manual && a.c != nil {
			a.c.Toast("当前版本不支持自动更新，请到官网下载最新版")
		}
		return
	}
	if manual {
		a.status.Set("正在检查更新…")
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		up, err := mygo.Updater.Check(ctx)
		c := a.c
		if c == nil {
			return
		}
		c.Post(func() {
			if err != nil {
				if manual {
					a.status.Set("检查更新失败：" + err.Error())
				}
				return
			}
			if up == nil {
				if manual {
					a.status.Set("已是最新版本")
					c.Toast("已是最新版本")
				}
				return
			}
			if !manual && up.Version == a.cfg.SkipUpdate {
				return
			}
			a.updateObject = up
			a.updateVer.Set(up.Version)
			a.updateNotes.Set(up.Notes)
			a.updateProg.Set(0)
			a.updateBusy.Set(false)
			a.updateErr.Set("")
			a.status.Set("发现新版本 " + up.Version)
			a.updateOpen.Set(true)
		})
	}()
}

func (a *appModel) installUpdate() {
	up := a.updateObject
	if up == nil {
		return
	}
	a.updateBusy.Set(true)
	a.updateErr.Set("")
	go func() {
		err := up.Install(context.Background(), func(done, total int64) {
			if total <= 0 || a.c == nil {
				return
			}
			p := float64(done) / float64(total)
			a.c.Post(func() { a.updateProg.Set(p) })
		})
		c := a.c
		if c == nil {
			return
		}
		c.Post(func() {
			a.updateBusy.Set(false)
			if err != nil {
				a.updateErr.Set("安装失败：" + err.Error())
				return
			}
			mygo.App.Relaunch()
		})
	}()
}

func (a *appModel) skipUpdate() {
	if a.updateObject != nil {
		a.cfg.SkipUpdate = a.updateObject.Version
		_ = a.cfg.save()
	}
	a.updateOpen.Set(false)
}

func (a *appModel) aboutView() {
	ui.ScrollView().Style(s.Grow(1), s.Padding(16), s.Gap(14)).Children(func() {
		ui.Column().Style(cardStyle).Children(func() {
			ui.Text("年度目标").Style(s.FontSize(24), s.FontWeight(s.Bold))
			ui.Text(func() string {
				return "版本 " + mygo.App.Version()
			}).Style(s.TextColor(s.Palette.Accent), s.FontSize(14), s.FontWeight(s.Bold))
			ui.Text("用 Go + MyGo 构建的原生桌面应用，数据通过 Supabase 在你的设备间同步。").
				Style(s.FontSize(13), mutedStyle)
			ui.Text(a.status).Style(s.FontSize(12), mutedStyle)
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.PrimaryButton("检查更新").OnClick(func() { a.checkForUpdates(true) })
				ui.Button("更新日志").OnClick(func() {
					_ = mygo.Shell.OpenExternal("https://github.com/ipony211-netizen/yeargoals/releases")
				})
				ui.Button("官网下载").OnClick(func() {
					_ = mygo.Shell.OpenExternal("https://ipony211-netizen.github.io/yeargoals/")
				})
			})
			if isMobile() {
				ui.Text("Android 版请从官网或 GitHub Releases 下载新安装包更新。").
					Style(s.FontSize(12), mutedStyle)
			}
		})

		ui.Column().Style(cardStyle).Children(func() {
			ui.Text("自动更新").Style(titleStyle)
			ui.Text("每次启动会自动检查 GitHub 上的新版本；发现更新时弹窗提示，一键下载安装并重启。所有更新包都经过 Ed25519 签名校验。").
				Style(s.FontSize(13), mutedStyle)
		})
	})
}

func (a *appModel) updateDialog(panel ui.Element) {
	panel.Label("发现新版本")
	ui.Column().Style(dialogWidth(), s.Gap(12)).Children(func() {
		ui.Text(func() string { return "发现新版本 " + a.updateVer.Get() }).Style(titleStyle)
		ui.Text("当前版本：" + mygo.App.Version()).Style(s.FontSize(12), mutedStyle)
		ui.Text(a.updateNotes).Style(s.FontSize(13), s.MaxLines(8))
		ui.Show(a.updateBusy, func() {
			ui.ProgressBar(func() float64 { return a.updateProg.Get() }).Style(s.Height(8), s.Radius(4))
		})
		ui.Text(a.updateErr).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button("跳过此版本").OnClick(func() { a.skipUpdate() })
			ui.Button("稍后").OnClick(func() { a.updateOpen.Set(false) })
			ui.PrimaryButton(func() string {
				if a.updateBusy.Get() {
					return "安装中…"
				}
				return "立即更新并重启"
			}).Disabled(a.updateBusy).OnClick(func() { a.installUpdate() })
		})
	})
}

func main() {
	a := newAppModel()
	mygo.App.SetName("年度目标")
	mygo.App.OnOpenURL(func(rawURL string) { a.handleOpenURL(rawURL) })
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "年度目标",
			Width:     960,
			Height:    680,
			MinWidth: func() int {
				if isMobile() {
					return 320
				}
				return 520
			}(),
			MinHeight: func() int {
				if isMobile() {
					return 480
				}
				return 420
			}(),
			StateKey:  "main",
			Content:   ui.View(a.view),
		})
		if a.recovery != "" && a.c != nil {
			a.resetInfo.Set("已收到重置链接，请设置新密码")
			a.resetLink.Set(a.recovery)
			a.resetOpen.Set(true)
		}
		a.refresh()
		a.checkForUpdates(false)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
