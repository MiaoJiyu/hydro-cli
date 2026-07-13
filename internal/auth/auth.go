package auth

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"hydro-cli/internal/config"
)

// cookieRecord is the JSON representation persisted to disk. It mirrors
// the fields of http.Cookie that we need to rebuild the jar later.
type cookieRecord struct {
	Name    string    `json:"name"`
	Value   string    `json:"value"`
	Path    string    `json:"path"`
	Domain  string    `json:"domain"`
	Expires time.Time `json:"expires"`
}

// CookiePath returns the absolute path to the cookie store file.
func CookiePath() (string, error) {
	dir, err := config.ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "cookies.json"), nil
}

// Login authenticates against the HydroOJ server at baseURL using the
// provided credentials. On success, the session cookies are persisted
// to CookiePath(). The HTTP client does not follow redirects so the
// 302 success response can be inspected directly.
func Login(baseURL, username, password string) error {
	form := url.Values{}
	form.Set("uname", username)
	form.Set("password", password)
	form.Set("tfa", "")
	form.Set("authnChallenge", "")

	endpoint := strings.TrimSuffix(baseURL, "/") + "/login"
	req, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("login request: %w", err)
	}
	defer resp.Body.Close()
	// Drain the body so the connection can be reused.
	_, _ = io.Copy(io.Discard, resp.Body)

	switch resp.StatusCode {
	case http.StatusForbidden:
		return fmt.Errorf("invalid username or password (403 Forbidden)")
	case http.StatusFound: // 302
		// fall through — success path
	default:
		return fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	cookies := resp.Cookies()
	if err := saveCookies(cookies); err != nil {
		return fmt.Errorf("save cookies: %w", err)
	}
	return nil
}

// saveCookies serializes the given cookies to CookiePath() with mode 0600.
func saveCookies(cookies []*http.Cookie) error {
	dir, err := config.ConfigDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}

	records := make([]cookieRecord, 0, len(cookies))
	for _, c := range cookies {
		records = append(records, cookieRecord{
			Name:    c.Name,
			Value:   c.Value,
			Path:    c.Path,
			Domain:  c.Domain,
			Expires: c.Expires,
		})
	}

	path, err := CookiePath()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal cookies: %w", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write cookies: %w", err)
	}
	return nil
}

// LoadCookies reads the cookie store and returns the cookies. If the
// file does not exist, it returns nil without an error.
func LoadCookies() ([]*http.Cookie, error) {
	path, err := CookiePath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read cookies: %w", err)
	}

	var records []cookieRecord
	if err := json.Unmarshal(data, &records); err != nil {
		return nil, fmt.Errorf("parse cookies: %w", err)
	}

	cookies := make([]*http.Cookie, 0, len(records))
	for _, r := range records {
		cookies = append(cookies, &http.Cookie{
			Name:    r.Name,
			Value:   r.Value,
			Path:    r.Path,
			Domain:  r.Domain,
			Expires: r.Expires,
		})
	}
	return cookies, nil
}

// CookieJar returns a net/http/cookiejar populated with the persisted
// cookies, ready for use by submit/history commands. The base URL is
// parsed from the loaded config so cookies attach to the right origin.
func CookieJar() (http.CookieJar, error) {
	cfg, err := config.LoadConfig()
	if err != nil && err != config.ErrConfigNotInitialized {
		return nil, err
	}
	if cfg == nil {
		cfg = &config.Config{}
	}

	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("create cookie jar: %w", err)
	}

	cookies, err := LoadCookies()
	if err != nil {
		return nil, err
	}
	if len(cookies) == 0 {
		return jar, nil
	}

	// Attach cookies to the server origin so they are sent on
	// subsequent requests.
	u, err := url.Parse(cfg.BaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse base url: %w", err)
	}
	jar.SetCookies(u, cookies)
	return jar, nil
}
