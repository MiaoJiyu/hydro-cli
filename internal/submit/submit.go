package submit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"hydro-cli/internal/auth"
	"hydro-cli/internal/config"
)

// Record represents a single submission entry persisted to history.json.
type Record struct {
	RecordID      string    `json:"record_id"`
	PID           string    `json:"pid"`
	JudgingStatus string    `json:"judging_status"`
	StatusCode    int       `json:"status_code"`
	Lang          string    `json:"lang"`
	FileSize      int64     `json:"file_size"`
	FilePath      string    `json:"file_path"`
	FileContent   string    `json:"file_content"`
	SubmittedAt   time.Time `json:"submitted_at"`
}

// HistoryPath returns the absolute path to the submission history file,
// located at <user-home>/.hydro-cli/history.json.
func HistoryPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot determine user home directory: %w", err)
	}
	return filepath.Join(home, ".hydro-cli", "history.json"), nil
}

// LoadHistory reads and returns the submission history. If the file does
// not exist, an empty slice is returned without error.
func LoadHistory() ([]Record, error) {
	path, err := HistoryPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []Record{}, nil
		}
		return nil, fmt.Errorf("read history: %w", err)
	}
	var rs []Record
	if err := json.Unmarshal(data, &rs); err != nil {
		return nil, fmt.Errorf("parse history: %w", err)
	}
	if rs == nil {
		rs = []Record{}
	}
	return rs, nil
}

// SaveHistory writes the given records to history.json with mode 0600,
// creating the parent directory (mode 0700) as needed.
func SaveHistory(rs []Record) error {
	path, err := HistoryPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create history dir: %w", err)
	}
	data, err := json.MarshalIndent(rs, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal history: %w", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write history: %w", err)
	}
	return nil
}

// AppendHistory loads the current history, appends r, and saves.
func AppendHistory(r Record) error {
	rs, err := LoadHistory()
	if err != nil {
		return err
	}
	rs = append(rs, r)
	return SaveHistory(rs)
}

// updateRecord finds the record with the given RecordID in history and
// rewrites it with the supplied mutator, then persists the file.
func updateRecord(recordID string, mutate func(*Record)) error {
	rs, err := LoadHistory()
	if err != nil {
		return err
	}
	for i := range rs {
		if rs[i].RecordID == recordID {
			mutate(&rs[i])
			return SaveHistory(rs)
		}
	}
	return fmt.Errorf("record not found in history: %s", recordID)
}

// noRedirectClient returns an *http.Client wired with the cookie jar
// that does not follow redirects.
func noRedirectClient(jar http.CookieJar) *http.Client {
	return &http.Client{
		Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// followClient returns an *http.Client wired with the cookie jar that
// follows redirects normally.
func followClient(jar http.CookieJar) *http.Client {
	return &http.Client{Jar: jar}
}

// Run executes the full submit flow for the given problem ID and file.
// If lang is empty, the configured default language is used.
func Run(pid, filePath, lang string) error {
	cfg, err := config.LoadConfig()
	if err != nil {
		return err
	}
	baseURL := strings.TrimSuffix(cfg.BaseURL, "/")
	if lang == "" {
		lang = cfg.Lang
	}

	if pid == "" {
		return fmt.Errorf("problem id is required")
	}

	jar, err := auth.CookieJar()
	if err != nil {
		return fmt.Errorf("load cookies: %w", err)
	}

	// Step 3: verify the problem exists.
	checkURL := fmt.Sprintf("%s/p/%s", baseURL, pid)
	checkReq, err := http.NewRequest(http.MethodGet, checkURL, nil)
	if err != nil {
		return fmt.Errorf("build check request: %w", err)
	}
	checkResp, err := noRedirectClient(jar).Do(checkReq)
	if err != nil {
		return fmt.Errorf("check problem: %w", err)
	}
	_, _ = io.Copy(io.Discard, checkResp.Body)
	_ = checkResp.Body.Close()
	switch checkResp.StatusCode {
	case http.StatusNotFound:
		return fmt.Errorf("problem %s not found", pid)
	case http.StatusOK:
		// continue
	default:
		return fmt.Errorf("unexpected status checking problem: %d", checkResp.StatusCode)
	}

	// Step 4: resolve and validate file path.
	absPath, err := filepath.Abs(filePath)
	if err != nil {
		return fmt.Errorf("resolve file path: %w", err)
	}
	info, err := os.Stat(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("file not found: %s", absPath)
		}
		return fmt.Errorf("stat file: %w", err)
	}
	if info.IsDir() {
		return fmt.Errorf("file not found: %s", absPath)
	}

	// Step 5: read file content.
	content, err := os.ReadFile(absPath)
	if err != nil {
		return fmt.Errorf("read file: %w", err)
	}
	fileSize := int64(len(content))

	// Step 6: build and send the multipart submit request.
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	if err := writer.WriteField("lang", lang); err != nil {
		return fmt.Errorf("write lang field: %w", err)
	}
	if err := writer.WriteField("code", string(content)); err != nil {
		return fmt.Errorf("write code field: %w", err)
	}

	// Manual file part: empty filename, application/octet-stream, no content.
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", `form-data; name="file"; filename=""`)
	h.Set("Content-Type", "application/octet-stream")
	part, err := writer.CreatePart(h)
	if err != nil {
		return fmt.Errorf("create file part: %w", err)
	}
	if _, err := part.Write(nil); err != nil {
		return fmt.Errorf("write file part: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("close multipart writer: %w", err)
	}

	submitURL := fmt.Sprintf("%s/p/%s/submit", baseURL, pid)
	req, err := http.NewRequest(http.MethodPost, submitURL, body)
	if err != nil {
		return fmt.Errorf("build submit request: %w", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := noRedirectClient(jar).Do(req)
	if err != nil {
		return fmt.Errorf("submit request: %w", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()

	// Step 7: parse the response.
	if resp.StatusCode != http.StatusFound {
		return fmt.Errorf("submit failed: status %d", resp.StatusCode)
	}
	location := resp.Header.Get("Location")
	const recordPrefix = "/record/"
	if !strings.HasPrefix(location, recordPrefix) {
		return fmt.Errorf("submit failed: unexpected Location header: %q", location)
	}
	recordID := strings.TrimPrefix(location, recordPrefix)
	// Strip any trailing path or query that the server might append.
	if idx := strings.IndexAny(recordID, "/?"); idx >= 0 {
		recordID = recordID[:idx]
	}

	// Step 8: build the Record and persist.
	record := Record{
		RecordID:      recordID,
		PID:           pid,
		JudgingStatus: "",
		StatusCode:    0,
		Lang:          lang,
		FileSize:      fileSize,
		FilePath:      absPath,
		FileContent:   string(content),
		SubmittedAt:   time.Now(),
	}
	if err := AppendHistory(record); err != nil {
		return fmt.Errorf("save history: %w", err)
	}

	// Step 10: notify and poll.
	fmt.Printf("Submitted. Record ID: %s. Tracking judging progress...\n", recordID)
	return pollStatus(baseURL, recordID)
}

// statusTextRe captures the human-readable status text on the record page.
var statusTextRe = regexp.MustCompile(`record-status--text[^>]*>([^<]+)<`)

// statusCodeRe captures the numeric status code embedded in the page.
var statusCodeRe = regexp.MustCompile(`id="status"[^>]*data-status="(-?\d+)"`)

// terminalStatusCodes are the non-terminal status codes used by HydroOJ.
// 0=Waiting, 20=Running, 21=Compiling, 22=Fetched.
func isTerminal(code int) bool {
	switch code {
	case 0, 20, 21, 22:
		return false
	}
	return true
}

// pollStatus repeatedly fetches the record page, printing status updates
// until a terminal status is reached, at which point the history record
// is updated with the final values.
//
// Error handling:
//   - If the server returns a non-200 response (after following redirects),
//     polling aborts immediately.
//   - If the response is 200 but neither status regex matches (e.g. session
//     expired and we silently landed on /login), we count consecutive
//     no-match polls and abort after 3.
//   - A hard cap of 60 polls (≈10 minutes at 10s each) prevents unbounded
//     looping on a stuck judge.
//
// On any error return, the history record is left with its initially-written
// empty JudgingStatus / StatusCode=0 rather than writing a misleading value;
// callers can re-run or inspect the record page manually. We deliberately do
// NOT write "Unknown" to the history file to keep the failure visible (an
// empty status is distinguishable from a real "Unknown" judging status).
func pollStatus(baseURL, recordID string) error {
	jar, err := auth.CookieJar()
	if err != nil {
		return fmt.Errorf("load cookies: %w", err)
	}
	client := followClient(jar)
	recordURL := fmt.Sprintf("%s/record/%s", baseURL, recordID)

	const maxPolls = 60
	const maxNoMatch = 30

	var pollCount, noMatchCount int
	for {
		pollCount++
		if pollCount > maxPolls {
			return fmt.Errorf("polling timed out after %d attempts (10 minutes)", maxPolls)
		}

		req, err := http.NewRequest(http.MethodGet, recordURL, nil)
		if err != nil {
			return fmt.Errorf("build poll request: %w", err)
		}
		resp, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("poll request: %w", err)
		}
		bodyBytes, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			return fmt.Errorf("read poll response: %w", err)
		}

		if resp.StatusCode != http.StatusOK {
			fmt.Fprintf(os.Stderr, "[record %s] polling failed: server returned status %d for %s\n", recordID, resp.StatusCode, recordURL)
			return fmt.Errorf("polling failed: server returned status %d for /record/%s", resp.StatusCode, recordID)
		}

		body := string(bodyBytes)

		statusText := ""
		if m := statusTextRe.FindStringSubmatch(body); len(m) >= 2 {
			statusText = strings.TrimSpace(m[1])
		}

		statusCode := 0
		if m := statusCodeRe.FindStringSubmatch(body); len(m) >= 2 {
			if v, perr := strconv.Atoi(m[1]); perr == nil {
				statusCode = v
			}
		}

		// Detect a 200 page that lacks both markers — most likely the
		// session expired and we were redirected to /login (which is 200).
		matched := statusText != "" || statusCode != 0
		if !matched {
			noMatchCount++
			if noMatchCount >= maxNoMatch {
				return fmt.Errorf("polling failed: could not parse status from record page after %d attempts (session may have expired)", noMatchCount)
			}
			fmt.Fprintf(os.Stderr, "[record %s] no status markers found (attempt %d/%d)\n", recordID, noMatchCount, maxNoMatch)
			time.Sleep(1 * time.Second)
			continue
		}
		noMatchCount = 0

		fmt.Printf("[record %s] status: %s (code %d)\n", recordID, statusText, statusCode)

		if isTerminal(statusCode) {
			if err := updateRecord(recordID, func(r *Record) {
				r.JudgingStatus = statusText
				r.StatusCode = statusCode
			}); err != nil {
				return fmt.Errorf("update history: %w", err)
			}
			return nil
		}

		time.Sleep(1 * time.Second)
	}
}
