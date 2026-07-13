package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	"hydro-cli/internal/auth"
	"hydro-cli/internal/config"
	"hydro-cli/internal/history"
	"hydro-cli/internal/submit"

	"github.com/spf13/cobra"
)

// version is the build version, injected at build time via:
//   go build -ldflags "-X main.version=<value>"
// It is displayed by the root command's --version flag.
var version = "dev"

func main() {
	// Load local environment configuration (.envd / .env) if present.
	// This must run before command execution so that HYDRO_CLI_BASE_URL
	// and similar variables are available during setup.
	_ = config.LoadDotEnv()

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

var rootCmd = &cobra.Command{
	Use:     "hydro-cli",
	Short:   "HydroOJ command-line client",
	Long:    "hydro-cli is a command-line client for interacting with a HydroOJ server.",
	Version: version,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		// Skip auto-setup for commands that don't need a fully
		// initialized config. `env` re-runs setup explicitly; `help`
		// and `completion` are pure metadata.
		switch cmd.Name() {
		case "env", "help", "completion":
			return nil
		}

		_, err := config.LoadConfig()
		if err == nil {
			return nil
		}
		if errors.Is(err, config.ErrConfigNotInitialized) {
			fmt.Println("First-time setup:")
			return config.SetupEnv()
		}
		return err
	},
}

var envCmd = &cobra.Command{
	Use:   "env",
	Short: "Re-run initial configuration",
	RunE: func(cmd *cobra.Command, args []string) error {
		return config.SetupEnv()
	},
}

var loginCmd = &cobra.Command{
	Use:   "login [username]",
	Short: "Authenticate against the HydroOJ server and save session cookies",
	Args:  cobra.MaximumNArgs(1),
	RunE:  runLogin,
}

var submitCmd = &cobra.Command{
	Use:   "submit [pid] [file] [lang]",
	Short: "Submit a solution file to a HydroOJ problem",
	Args:  cobra.MaximumNArgs(3),
	RunE:  runSubmit,
}

var historyCmd = &cobra.Command{
	Use:   "history [arg]",
	Short: "List submission history pages or show a record's details",
	Args:  cobra.MaximumNArgs(1),
	RunE:  runHistory,
}

func runSubmit(cmd *cobra.Command, args []string) error {
	var pid, filePath, lang string
	in := bufio.NewReader(os.Stdin)

	switch len(args) {
	case 3:
		pid = args[0]
		filePath = args[1]
		lang = args[2]
	case 2:
		pid = args[0]
		filePath = args[1]
		lang = ""
	case 1:
		pid = args[0]
		filePath = ""
		lang = ""
	default:
		pid = ""
		filePath = ""
		lang = ""
	}

	if pid == "" {
		fmt.Print("Problem ID: ")
		line, err := in.ReadString('\n')
		if err != nil {
			return fmt.Errorf("read problem id: %w", err)
		}
		pid = strings.TrimSpace(line)
	}
	if filePath == "" {
		fmt.Print("File path: ")
		line, err := in.ReadString('\n')
		if err != nil {
			return fmt.Errorf("read file path: %w", err)
		}
		filePath = strings.TrimSpace(line)
	}

	if err := submit.Run(pid, filePath, lang); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	return nil
}

func runHistory(cmd *cobra.Command, args []string) error {
	arg := ""
	if len(args) == 1 {
		arg = args[0]
	}

	// Reuse the shared parser so page/record-id handling stays in one place.
	page, isPage, err := history.ParsePageArg(arg)
	if err != nil {
		return err
	}
	if isPage {
		return history.ListRecords(page)
	}
	// Non-numeric arg → treat as a record ID.
	return history.ShowDetail(arg)
}

func runLogin(cmd *cobra.Command, args []string) error {
	var username, password string

	in := bufio.NewReader(os.Stdin)
	switch len(args) {
	case 1:
		username = args[0]
	default:
		fmt.Print("Username: ")
		line, err := in.ReadString('\n')
		if err != nil {
			return fmt.Errorf("read username: %w", err)
		}
		username = strings.TrimSpace(line)
	}

	// The password is always read interactively so it never appears in
	// the process list or shell history.
	fmt.Print("Password: ")
	line, err := in.ReadString('\n')
	if err != nil {
		return fmt.Errorf("read password: %w", err)
	}
	password = strings.TrimSpace(line)

	cfg, err := config.LoadConfig()
	if err != nil {
		return err
	}
	if cfg.BaseURL == "" {
		return errors.New("base URL not configured; run `hydro-cli env` first")
	}

	if err := auth.Login(cfg.BaseURL, username, password); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return err
	}

	path, err := auth.CookiePath()
	if err != nil {
		return err
	}
	fmt.Printf("Login successful, cookies saved to %s\n", path)
	return nil
}

func init() {
	rootCmd.AddCommand(envCmd, loginCmd, submitCmd, historyCmd)
}
