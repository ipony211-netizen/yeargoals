package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/netproxy"
)

// Config holds the Supabase connection settings and the persisted login session.
type Config struct {
	URL      string `json:"url"`
	AnonKey  string `json:"anon_key"`
	Email    string `json:"email,omitempty"`
	UserID   string `json:"user_id,omitempty"`
	Token    string  `json:"access_token,omitempty"`
	Refresh  string  `json:"refresh_token,omitempty"`
	Profile    Profile `json:"profile,omitempty"`
	Theme      string  `json:"theme,omitempty"`
	Appearance string  `json:"appearance,omitempty"`
	SkipUpdate string  `json:"skip_update,omitempty"`
}

func configPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	appDir := filepath.Join(dir, "yeargoals")
	if err := os.MkdirAll(appDir, 0700); err != nil {
		return "", err
	}
	return filepath.Join(appDir, "config.json"), nil
}

func loadConfig() Config {
	var c Config
	p, err := configPath()
	if err != nil {
		return c
	}
	if b, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	return c
}

func (c Config) save() error {
	p, err := configPath()
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0600)
}

type cacheData struct {
	Year     int     `json:"year"`
	Goals    []Goal  `json:"goals"`
	Entries  []Entry `json:"entries"`
	CachedAt string  `json:"cached_at"`
}

func cachePath() (string, error) {
	p, err := configPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(p), "cache.json"), nil
}

func loadCache() cacheData {
	var d cacheData
	p, err := cachePath()
	if err != nil {
		return d
	}
	if b, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(b, &d)
	}
	return d
}

func saveCache(d cacheData) error {
	p, err := cachePath()
	if err != nil {
		return err
	}
	d.CachedAt = time.Now().Format(time.RFC3339)
	b, err := json.Marshal(d)
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0600)
}

type sbClient struct {
	cfg         Config
	http        *http.Client
	LastProfile Profile
}

func newSBClient(cfg Config) *sbClient {
	return &sbClient{
		cfg:  cfg,
		http: &http.Client{Transport: netproxy.Transport(), Timeout: 60 * time.Second},
	}
}

func (s *sbClient) base() string { return strings.TrimRight(s.cfg.URL, "/") }

func (s *sbClient) do(method, path string, body any, authed bool) ([]byte, int, error) {
	return s.doPrefer(method, path, body, authed, "")
}

func (s *sbClient) doPrefer(method, path string, body any, authed bool, prefer string) ([]byte, int, error) {
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
	}
	return s.doRaw(method, path, payload, "application/json", authed, map[string]string{"Prefer": prefer})
}

func (s *sbClient) doRaw(method, path string, payload []byte, contentType string, authed bool, headers map[string]string) ([]byte, int, error) {
	var rdr io.Reader
	if payload != nil {
		rdr = bytes.NewReader(payload)
	}
	req, err := http.NewRequest(method, s.base()+path, rdr)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("apikey", s.cfg.AnonKey)
	if contentType != "" && payload != nil {
		req.Header.Set("Content-Type", contentType)
	}
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	if authed {
		if s.cfg.Token == "" {
			return nil, 0, errors.New("尚未登录")
		}
		req.Header.Set("Authorization", "Bearer "+s.cfg.Token)
	}
	resp, err := s.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return b, resp.StatusCode, err
}

type authResp struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	User         struct {
		ID           string         `json:"id"`
		Email        string         `json:"email"`
		UserMetadata map[string]any `json:"user_metadata"`
	} `json:"user"`
}

func (s *sbClient) signIn(email, password string) error {
	b, code, err := s.do(http.MethodPost, "/auth/v1/token?grant_type=password", map[string]string{
		"email": email, "password": password,
	}, false)
	if err != nil {
		return err
	}
	if code >= 300 {
		return sbError(b, code)
	}
	var a authResp
	if err := json.Unmarshal(b, &a); err != nil {
		return err
	}
	if a.AccessToken == "" {
		return errors.New("登录响应缺少访问令牌")
	}
	s.cfg.Email = email
	s.cfg.UserID = a.User.ID
	s.cfg.Token = a.AccessToken
	s.cfg.Refresh = a.RefreshToken
	s.cfg.Profile = profileFromMetadata(a.User.UserMetadata)
	s.LastProfile = s.cfg.Profile
	return s.cfg.save()
}

func (s *sbClient) signUp(email, password string) error {
	b, code, err := s.do(http.MethodPost, "/auth/v1/signup", map[string]string{
		"email": email, "password": password,
	}, false)
	if err != nil {
		return err
	}
	if code >= 300 {
		return sbError(b, code)
	}
	var a authResp
	_ = json.Unmarshal(b, &a)
	if a.AccessToken == "" {
		return errors.New("注册成功：请先在 Supabase 邮箱里确认，再点「登录」")
	}
	s.cfg.Email = email
	s.cfg.UserID = a.User.ID
	s.cfg.Token = a.AccessToken
	s.cfg.Refresh = a.RefreshToken
	s.cfg.Profile = profileFromMetadata(a.User.UserMetadata)
	s.LastProfile = s.cfg.Profile
	return s.cfg.save()
}

// recover sends a password reset email. It first tries the app's custom URL
// scheme, falling back to Supabase's configured Site URL if not allowlisted.
func (s *sbClient) recover(email string) (bool, error) {
	for _, redirect := range []string{"yeargoals://reset-password", ""} {
		body := map[string]any{"email": email}
		if redirect != "" {
			body["redirect_to"] = redirect
		}
		b, code, err := s.do(http.MethodPost, "/auth/v1/recover", body, false)
		if err != nil {
			return false, err
		}
		if code < 300 {
			return redirect != "", nil
		}
		if redirect == "" {
			return false, sbError(b, code)
		}
	}
	return false, nil
}

func (s *sbClient) updatePasswordWithToken(token, newPwd string) error {
	payload, err := json.Marshal(map[string]string{"password": newPwd})
	if err != nil {
		return err
	}
	b, code, err := s.doRaw(http.MethodPut, "/auth/v1/user", payload, "application/json", false,
		map[string]string{"Authorization": "Bearer " + token})
	if err != nil {
		return err
	}
	if code >= 300 {
		return sbError(b, code)
	}
	return nil
}

func (s *sbClient) changePassword(email, currentPwd, newPwd string) error {
	b, code, err := s.do(http.MethodPost, "/auth/v1/token?grant_type=password", map[string]string{
		"email": email, "password": currentPwd,
	}, false)
	if err != nil {
		return err
	}
	if code >= 300 {
		return errors.New("当前密码不正确")
	}
	var a authResp
	if err := json.Unmarshal(b, &a); err != nil || a.AccessToken == "" {
		return errors.New("验证当前密码失败")
	}
	return s.updatePasswordWithToken(a.AccessToken, newPwd)
}

func (s *sbClient) refresh() error {
	if s.cfg.Refresh == "" {
		return errors.New("登录已过期，请重新登录")
	}
	b, code, err := s.do(http.MethodPost, "/auth/v1/token?grant_type=refresh_token", map[string]string{
		"refresh_token": s.cfg.Refresh,
	}, false)
	if err != nil {
		return err
	}
	if code >= 300 {
		return sbError(b, code)
	}
	var a authResp
	if err := json.Unmarshal(b, &a); err != nil {
		return err
	}
	s.cfg.Token = a.AccessToken
	s.cfg.Refresh = a.RefreshToken
	return s.cfg.save()
}

func (s *sbClient) signOut() {
	if s.cfg.Token != "" {
		_, _, _ = s.do(http.MethodPost, "/auth/v1/logout", nil, true)
	}
	s.cfg.Token = ""
	s.cfg.Refresh = ""
	s.cfg.Email = ""
	s.cfg.UserID = ""
	_ = s.cfg.save()
}

func sbError(b []byte, code int) error {
	var m struct {
		Message          string `json:"message"`
		ErrorDescription string `json:"error_description"`
		Error            string `json:"error"`
		Msg              string `json:"msg"`
	}
	_ = json.Unmarshal(b, &m)
	for _, t := range []string{m.Message, m.ErrorDescription, m.Error, m.Msg} {
		if t != "" {
			return fmt.Errorf("%d: %s", code, t)
		}
	}
	msg := strings.TrimSpace(string(b))
	if len(msg) > 200 {
		msg = msg[:200]
	}
	return fmt.Errorf("请求失败 (%d): %s", code, msg)
}

// api calls PostgREST, refreshing the access token once on a 401.
func (s *sbClient) api(method, path string, body any, prefer string) ([]byte, error) {
	call := func() ([]byte, int, error) {
		return s.doPrefer(method, path, body, true, prefer)
	}
	b, code, err := call()
	if err != nil {
		// Retry once on a transient transport error (timeout, dropped connection).
		b, code, err = call()
	}
	if err != nil {
		return nil, err
	}
	if code == 401 {
		if err := s.refresh(); err != nil {
			return nil, err
		}
		b, code, err = call()
		if err != nil {
			return nil, err
		}
	}
	if code >= 300 {
		return nil, sbError(b, code)
	}
	return b, nil
}

// Profile is the user's display info stored in Supabase Auth user_metadata.
type Profile struct {
	DisplayName string `json:"display_name,omitempty"`
	AvatarURL   string `json:"avatar_url,omitempty"`
	AvatarEmoji string `json:"avatar_emoji,omitempty"`
	Theme       string `json:"theme,omitempty"`
	Appearance  string `json:"appearance,omitempty"`
}

func profileFromMetadata(m map[string]any) Profile {
	var p Profile
	if v, ok := m["display_name"].(string); ok {
		p.DisplayName = v
	}
	if v, ok := m["avatar_url"].(string); ok {
		p.AvatarURL = v
	}
	if v, ok := m["avatar_emoji"].(string); ok {
		p.AvatarEmoji = v
	}
	if v, ok := m["theme"].(string); ok {
		p.Theme = v
	}
	if v, ok := m["appearance"].(string); ok {
		p.Appearance = v
	}
	return p
}

func (s *sbClient) getUser() (Profile, error) {
	b, code, err := s.do(httpGet, "/auth/v1/user", nil, true)
	if err != nil {
		return Profile{}, err
	}
	if code >= 300 {
		return Profile{}, sbError(b, code)
	}
	var u struct {
		UserMetadata map[string]any `json:"user_metadata"`
	}
	if err := json.Unmarshal(b, &u); err != nil {
		return Profile{}, err
	}
	s.LastProfile = profileFromMetadata(u.UserMetadata)
	return s.LastProfile, nil
}

func (s *sbClient) updateProfile(p Profile) (Profile, error) {
	data := map[string]any{
		"display_name": p.DisplayName,
		"avatar_emoji": p.AvatarEmoji,
		"avatar_url":   p.AvatarURL,
		"theme":        p.Theme,
		"appearance":   p.Appearance,
	}
	b, code, err := s.do(http.MethodPut, "/auth/v1/user", map[string]any{"data": data}, true)
	if err != nil {
		return Profile{}, err
	}
	if code >= 300 {
		return Profile{}, sbError(b, code)
	}
	var u struct {
		UserMetadata map[string]any `json:"user_metadata"`
	}
	if err := json.Unmarshal(b, &u); err != nil {
		return Profile{}, err
	}
	s.LastProfile = profileFromMetadata(u.UserMetadata)
	return s.LastProfile, nil
}

// uploadAvatar uploads the image to the public "avatars" Storage bucket
// under <uid>/avatar.<ext> and returns its public URL.
func (s *sbClient) uploadAvatar(data []byte, ext string) (string, error) {
	if s.cfg.UserID == "" {
		return "", errors.New("缺少用户 ID，请重新登录")
	}
	path := "/storage/v1/object/avatars/" + s.cfg.UserID + "/avatar." + ext
	b, code, err := s.doRaw(http.MethodPost, path, data, contentTypeOf(ext), true,
		map[string]string{"x-upsert": "true"})
	if err != nil {
		return "", err
	}
	if code >= 300 {
		return "", fmt.Errorf("上传头像失败 (%d)：请先在 Supabase 的 SQL Editor 执行 supabase/storage.sql 创建 avatars 存储桶。%s", code, snippet(b))
	}
	return s.base() + "/storage/v1/object/public/avatars/" + s.cfg.UserID + "/avatar." + ext, nil
}

func snippet(b []byte) string {
	t := strings.TrimSpace(string(b))
	if len(t) > 120 {
		t = t[:120]
	}
	return t
}

// jwtClaim reads a string claim from a Supabase JWT without verifying it
// (the token has already been accepted by the Auth server).
func jwtClaim(token, key string) string {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return ""
	}
	b, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims map[string]any
	if err := json.Unmarshal(b, &claims); err != nil {
		return ""
	}
	if v, ok := claims[key].(string); ok {
		return v
	}
	return ""
}

func contentTypeOf(ext string) string {
	switch strings.ToLower(ext) {
	case "jpg", "jpeg":
		return "image/jpeg"
	case "gif":
		return "image/gif"
	case "webp":
		return "image/webp"
	default:
		return "image/png"
	}
}
