package config

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// ErrConfigNotInitialized is returned by LoadConfig when the config file
// does not yet exist on disk. Callers should treat this as a signal to
// run SetupEnv().
var ErrConfigNotInitialized = errors.New("config not initialized")

// Environment variable names used to supply configuration without
// hardcoding sensitive values (such as the server address) in source.
const (
	envBaseURL     = "HYDRO_CLI_BASE_URL"
	envDefaultLang = "HYDRO_CLI_DEFAULT_LANG"

	// defaultLang is the fallback submission language when none is
	// configured. This is a non-sensitive language identifier, not a
	// secret, so it is safe to keep as a compiled-in default.
	defaultLang = "cc.cc17o2"
)

// Config holds the persisted user configuration for hydro-cli.
type Config struct {
	BaseURL string `json:"base_url"`
	Lang    string `json:"lang"`
}

// ConfigDir returns the directory used to store hydro-cli state, located
// at <user-home>/.hydro-cli. The directory may not yet exist.
func ConfigDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot determine user home directory: %w", err)
	}
	return filepath.Join(home, ".hydro-cli"), nil
}

// ConfigPath returns the absolute path to the config JSON file.
func ConfigPath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// LoadConfig reads the config file from disk. If the file does not exist,
// it returns a zero-value Config and ErrConfigNotInitialized so callers
// can decide whether to trigger interactive setup.
func LoadConfig() (*Config, error) {
	path, err := ConfigPath()
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &Config{}, ErrConfigNotInitialized
		}
		return nil, fmt.Errorf("read config: %w", err)
	}

	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	return &c, nil
}

// SaveConfig writes the config as pretty JSON to ConfigPath(), creating
// the config directory (mode 0700) and the file (mode 0600) as needed.
func SaveConfig(c *Config) error {
	dir, err := ConfigDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}

	path, err := ConfigPath()
	if err != nil {
		return err
	}

	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}

	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return nil
}

// SetupEnv walks the user through initial configuration, prompting on
// stdin. Empty input accepts the default. After collecting input it
// persists the config and prints the destination path.
func SetupEnv() error {
	in := bufio.NewReader(os.Stdin)

	// The default server URL is sourced from the environment (e.g. a
	// loaded .envd file) rather than hardcoded, so the real address is
	// never committed to the repository.
	defaultBaseURL := os.Getenv(envBaseURL)
	baseURL, err := promptURL(in, "HydroOJ server URL", defaultBaseURL)
	if err != nil {
		return err
	}
	defaultLangVal := os.Getenv(envDefaultLang)
	if defaultLangVal == "" {
		defaultLangVal = defaultLang
	}
	lang, err := promptLine(in, "Submission language", defaultLangVal)
	if err != nil {
		return err
	}

	cfg := &Config{BaseURL: baseURL, Lang: lang}
	if err := SaveConfig(cfg); err != nil {
		return err
	}

	path, err := ConfigPath()
	if err != nil {
		return err
	}
	fmt.Printf("Configuration saved to %s\n", path)
	return nil
}

// promptLine asks for a value with the given default and returns the
// trimmed input, or the default if the user pressed enter.
func promptLine(in *bufio.Reader, label, def string) (string, error) {
	fmt.Printf("%s [%s]: ", label, def)
	line, err := in.ReadString('\n')
	if err != nil && err != io.EOF {
		return "", fmt.Errorf("read input: %w", err)
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return def, nil
	}
	return line, nil
}

// promptURL is like promptLine but validates that the value is an
// http/https URL, re-prompting on invalid input.
func promptURL(in *bufio.Reader, label, def string) (string, error) {
	for {
		val, err := promptLine(in, label, def)
		if err != nil {
			return "", err
		}
		if isValidHTTPURL(val) {
			return val, nil
		}
		fmt.Println("Invalid URL: must start with http:// or https://")
	}
}

// isValidHTTPURL checks that the string parses as a URL with an http
// or https scheme.
func isValidHTTPURL(s string) bool {
	if !strings.HasPrefix(s, "http://") && !strings.HasPrefix(s, "https://") {
		return false
	}
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https"
}

// LoadDotEnv reads local environment configuration from a .env-style file
// so that secrets like the server URL are kept out of the committed source.
// It looks for ".envd" first (the project's preferred local config file),
// then falls back to the conventional ".env". Files that do not exist are
// silently ignored. Existing process environment variables take precedence
// over values defined in the file. This is a minimal, dependency-free
// parser intended only for simple KEY=VALUE lines.
//
// Must be called before config is read (e.g. at program start) so that
// HYDRO_CLI_BASE_URL and similar variables are available during setup.
func LoadDotEnv() error {
	// Prefer .envd, fall back to .env.
	for _, name := range []string{".envd", ".env"} {
		if err := loadEnvFile(name); err != nil {
			return err
		}
	}
	return nil
}

// loadEnvFile parses a single dotenv file into the process environment.
// Missing files are not an error. Lines beginning with '#' and blank lines
// are skipped; surrounding single/double quotes around values are stripped.
func loadEnvFile(name string) error {
	f, err := os.Open(name)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("open %s: %w", name, err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.Index(line, "=")
		if idx < 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		val = strings.Trim(val, `"'`)
		if key == "" {
			continue
		}
		// Do not override variables already present in the environment.
		if os.Getenv(key) == "" {
			if err := os.Setenv(key, val); err != nil {
				return fmt.Errorf("set env %s: %w", key, err)
			}
		}
	}
	return scanner.Err()
}
