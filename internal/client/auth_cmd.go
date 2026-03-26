package client

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/avitamin/gopherspass/internal/domain"
)

const (
	OutputText = "text"
	OutputJSON = "json"

	exitCodeSuccess         = 0
	exitCodeError           = 1
	exitCodeUsage           = 2
	exitCodeAuth            = 3
	exitCodeDecrypt         = 4
	exitCodeVersionConflict = 5
)

const insecureTLSEnvVar = "GOPHERSPASS_ALLOW_INSECURE_TLS"

var errTerminalNotSupported = errors.New("terminal input is not supported")
var errSecurePasswordInputUnavailable = errors.New("secure password input is unavailable")

type CommandRunnerConfig struct {
	Stdin            io.Reader
	Stdout           io.Writer
	Stderr           io.Writer
	Version          string
	BuildDate        string
	SessionStore     *SessionStore
	PasswordReader   func(string) (string, error)
	AllowInsecureTLS bool
}

type CommandRunner struct {
	stdin            io.Reader
	stdout           io.Writer
	stderr           io.Writer
	version          string
	buildDate        string
	sessionStore     *SessionStore
	passwordReader   func(string) (string, error)
	allowInsecureTLS bool
}

type commonFlags struct {
	server   string
	timeout  time.Duration
	output   string
	insecure bool
}

type versionOutput struct {
	Version   string `json:"version"`
	BuildDate string `json:"build_date"`
}

type commandStatus struct {
	Status    string     `json:"status"`
	UserID    string     `json:"user_id,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

type cliError struct {
	ExitCode int
	Code     string
	Message  string
}

func NewCommandRunner(cfg CommandRunnerConfig) *CommandRunner {
	stdin := cfg.Stdin
	if stdin == nil {
		stdin = os.Stdin
	}

	stdout := cfg.Stdout
	if stdout == nil {
		stdout = io.Discard
	}

	stderr := cfg.Stderr
	if stderr == nil {
		stderr = io.Discard
	}

	sessionStore := cfg.SessionStore
	if sessionStore == nil {
		sessionStore = NewSessionStore()
	}

	passwordReader := cfg.PasswordReader
	if passwordReader == nil {
		passwordReader = newPasswordReader(stdin, stderr)
	}

	return &CommandRunner{
		stdin:            stdin,
		stdout:           stdout,
		stderr:           stderr,
		version:          cfg.Version,
		buildDate:        cfg.BuildDate,
		sessionStore:     sessionStore,
		passwordReader:   passwordReader,
		allowInsecureTLS: cfg.AllowInsecureTLS || insecureTLSAllowedFromEnv(),
	}
}

func (r *CommandRunner) Run(args []string) int {
	rootFlags, remaining, err := r.parseRootFlags(args)
	if err != nil {
		return r.fail(requestedOutput(args, OutputText), cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  err.Error(),
		})
	}

	if len(remaining) == 0 {
		if normalizedOutput(rootFlags.output) == OutputJSON {
			return r.fail(rootFlags.output, cliError{
				ExitCode: exitCodeUsage,
				Code:     domain.ErrorCodeInvalidRequest,
				Message:  "command is required",
			})
		}
		r.printUsage(r.stderr)
		return exitCodeUsage
	}

	command := remaining[0]
	commandArgs := remaining[1:]

	switch command {
	case "version":
		return r.runVersion(commandArgs, rootFlags)
	case "register":
		return r.runRegister(commandArgs, rootFlags)
	case "login":
		return r.runLogin(commandArgs, rootFlags)
	case "logout":
		return r.runLogout(commandArgs, rootFlags)
	case "list":
		return r.runList(commandArgs, rootFlags)
	case "get":
		return r.runGet(commandArgs, rootFlags)
	case "add":
		return r.runAdd(commandArgs, rootFlags)
	case "update":
		return r.runUpdate(commandArgs, rootFlags)
	case "delete":
		return r.runDelete(commandArgs, rootFlags)
	case "help", "-h", "--help":
		r.printUsage(r.stdout)
		return exitCodeSuccess
	default:
		if normalizedOutput(rootFlags.output) != OutputJSON {
			r.printUsage(r.stderr)
		}
		return r.fail(rootFlags.output, cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  fmt.Sprintf("unknown command: %s", command),
		})
	}
}

func (r *CommandRunner) runVersion(args []string, defaults commonFlags) int {
	requestedOutput := requestedOutput(args, defaults.output)
	flags, err := parseCommandFlags("version", args, defaults, nil)
	if err != nil {
		return r.fail(requestedOutput, cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  err.Error(),
		})
	}

	return r.writeOutput(flags.output, versionOutput{
		Version:   r.version,
		BuildDate: r.buildDate,
	}, fmt.Sprintf("version: %s\nbuild_date: %s\n", r.version, r.buildDate))
}

func (r *CommandRunner) runRegister(args []string, defaults commonFlags) int {
	var username string
	requestedOutput := requestedOutput(args, defaults.output)
	flags, err := parseCommandFlags("register", args, defaults, func(set *flag.FlagSet) {
		set.StringVar(&username, "username", "", "username")
	})
	if err != nil {
		return r.fail(requestedOutput, cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  err.Error(),
		})
	}

	if strings.TrimSpace(flags.server) == "" {
		return r.fail(flags.output, cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  "server URL is required",
		})
	}
	if strings.TrimSpace(username) == "" {
		return r.fail(flags.output, cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  "username is required",
		})
	}

	password, err := r.passwordReader("master password: ")
	if err != nil {
		return r.fail(flags.output, cliError{
			ExitCode: exitCodeError,
			Code:     domain.ErrorCodeInternalError,
			Message:  "failed to read password",
		})
	}

	apiClient, err := r.newAPIClient(flags, "")
	if err != nil {
		return r.fail(flags.output, cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  err.Error(),
		})
	}

	response, err := apiClient.Register(context.Background(), domain.RegisterRequest{
		Username: username,
		Password: password,
	})
	if err != nil {
		return r.fail(flags.output, r.mapCommandError(err))
	}
	if err := validateEncryptionMetadata(response.EncryptionMetadata); err != nil {
		return r.fail(flags.output, cliError{
			ExitCode: exitCodeError,
			Code:     domain.ErrorCodeInternalError,
			Message:  err.Error(),
		})
	}

	return r.writeOutput(flags.output, commandStatus{
		Status: "user registered",
		UserID: response.UserID,
	}, "user registered\n")
}

func (r *CommandRunner) runLogin(args []string, defaults commonFlags) int {
	var username string
	requestedOutput := requestedOutput(args, defaults.output)
	flags, err := parseCommandFlags("login", args, defaults, func(set *flag.FlagSet) {
		set.StringVar(&username, "username", "", "username")
	})
	if err != nil {
		return r.fail(requestedOutput, cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  err.Error(),
		})
	}

	if strings.TrimSpace(flags.server) == "" {
		return r.fail(flags.output, cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  "server URL is required",
		})
	}
	if strings.TrimSpace(username) == "" {
		return r.fail(flags.output, cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  "username is required",
		})
	}

	password, err := r.passwordReader("master password: ")
	if err != nil {
		return r.fail(flags.output, cliError{
			ExitCode: exitCodeError,
			Code:     domain.ErrorCodeInternalError,
			Message:  "failed to read password",
		})
	}

	apiClient, err := r.newAPIClient(flags, "")
	if err != nil {
		return r.fail(flags.output, cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  err.Error(),
		})
	}

	response, err := apiClient.Login(context.Background(), domain.LoginRequest{
		Username: username,
		Password: password,
	})
	if err != nil {
		return r.fail(flags.output, r.mapCommandError(err))
	}
	if err := validateEncryptionMetadata(response.EncryptionMetadata); err != nil {
		return r.fail(flags.output, cliError{
			ExitCode: exitCodeError,
			Code:     domain.ErrorCodeInternalError,
			Message:  err.Error(),
		})
	}

	if err := r.sessionStore.Write(Session{
		Token:              response.Token,
		ServerURL:          flags.server,
		EncryptionMetadata: response.EncryptionMetadata,
	}); err != nil {
		return r.fail(flags.output, cliError{
			ExitCode: exitCodeError,
			Code:     domain.ErrorCodeInternalError,
			Message:  "failed to save session",
		})
	}

	expiresAt := response.ExpiresAt
	return r.writeOutput(flags.output, commandStatus{
		Status:    "login successful",
		ExpiresAt: &expiresAt,
	}, "login successful\n")
}

func (r *CommandRunner) runLogout(args []string, defaults commonFlags) int {
	requestedOutput := requestedOutput(args, defaults.output)
	flags, err := parseCommandFlags("logout", args, defaults, nil)
	if err != nil {
		return r.fail(requestedOutput, cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  err.Error(),
		})
	}

	session, err := r.sessionStore.Read()
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			return r.fail(flags.output, cliError{
				ExitCode: exitCodeAuth,
				Code:     domain.ErrorCodeUnauthorized,
				Message:  "no active session",
			})
		}

		return r.fail(flags.output, cliError{
			ExitCode: exitCodeError,
			Code:     domain.ErrorCodeInternalError,
			Message:  "failed to read session",
		})
	}

	if err := validateAuthenticatedServerOverride(session.ServerURL, flags.server); err != nil {
		return r.fail(flags.output, cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  err.Error(),
		})
	}

	apiClient, err := r.newAPIClient(commonFlags{
		server:   session.ServerURL,
		timeout:  flags.timeout,
		output:   flags.output,
		insecure: flags.insecure,
	}, session.Token)
	if err != nil {
		return r.fail(flags.output, cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  err.Error(),
		})
	}

	logoutErr := apiClient.Logout(context.Background())
	if logoutErr != nil {
		return r.fail(flags.output, r.mapCommandError(logoutErr))
	}

	if err := r.sessionStore.Delete(); err != nil {
		return r.fail(flags.output, cliError{
			ExitCode: exitCodeError,
			Code:     domain.ErrorCodeInternalError,
			Message:  "failed to delete session",
		})
	}

	return r.writeOutput(flags.output, commandStatus{
		Status: "logout successful",
	}, "logout successful\n")
}

func (r *CommandRunner) newAPIClient(flags commonFlags, token string) (*Client, error) {
	return New(Config{
		BaseURL:          flags.server,
		Timeout:          flags.timeout,
		InsecureTLS:      flags.insecure,
		AllowInsecureTLS: r.allowInsecureTLS,
		WarningWriter:    r.stderr,
		Token:            token,
	})
}

func (r *CommandRunner) parseRootFlags(args []string) (commonFlags, []string, error) {
	flags := commonFlags{
		timeout: defaultTimeout,
		output:  OutputText,
	}

	set := flag.NewFlagSet("gopherspass", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	bindCommonFlags(set, &flags)
	if err := set.Parse(args); err != nil {
		return commonFlags{}, nil, err
	}
	if err := validateOutput(flags.output); err != nil {
		return commonFlags{}, nil, err
	}

	return flags, set.Args(), nil
}

func parseCommandFlags(name string, args []string, defaults commonFlags, extra func(*flag.FlagSet)) (commonFlags, error) {
	flags := defaults
	set := flag.NewFlagSet(name, flag.ContinueOnError)
	set.SetOutput(io.Discard)
	bindCommonFlags(set, &flags)
	if extra != nil {
		extra(set)
	}
	if err := set.Parse(args); err != nil {
		return commonFlags{}, err
	}
	if len(set.Args()) != 0 {
		return commonFlags{}, fmt.Errorf("unexpected arguments: %s", strings.Join(set.Args(), " "))
	}
	if err := validateOutput(flags.output); err != nil {
		return commonFlags{}, err
	}

	return flags, nil
}

func bindCommonFlags(set *flag.FlagSet, flags *commonFlags) {
	set.StringVar(&flags.server, "server", flags.server, "server base URL")
	set.DurationVar(&flags.timeout, "timeout", flags.timeout, "request timeout")
	set.StringVar(&flags.output, "output", flags.output, "output format: text or json")
	set.BoolVar(&flags.insecure, "insecure", flags.insecure, "disable TLS verification (requires GOPHERSPASS_ALLOW_INSECURE_TLS=1)")
}

func validateOutput(output string) error {
	switch strings.ToLower(strings.TrimSpace(output)) {
	case "", OutputText, OutputJSON:
		return nil
	default:
		return fmt.Errorf("unsupported output format: %s", output)
	}
}

func requestedOutput(args []string, defaultOutput string) string {
	for i := 0; i < len(args); i++ {
		argument := strings.TrimSpace(args[i])
		switch {
		case argument == "--output" && i+1 < len(args):
			if normalizedOutput(args[i+1]) == OutputJSON {
				return OutputJSON
			}
		case strings.HasPrefix(argument, "--output="):
			if normalizedOutput(strings.TrimPrefix(argument, "--output=")) == OutputJSON {
				return OutputJSON
			}
		}
	}

	return normalizedOutput(defaultOutput)
}

func (r *CommandRunner) writeOutput(output string, payload any, text string) int {
	if normalizedOutput(output) == OutputJSON {
		if err := writeJSON(r.stdout, payload); err != nil {
			return r.fail(OutputJSON, cliError{
				ExitCode: exitCodeError,
				Code:     domain.ErrorCodeInternalError,
				Message:  "failed to write output",
			})
		}
		return exitCodeSuccess
	}

	_, _ = io.WriteString(r.stdout, text)
	return exitCodeSuccess
}

func (r *CommandRunner) fail(output string, err cliError) int {
	if normalizedOutput(output) == OutputJSON {
		_ = writeJSON(r.stderr, map[string]string{
			"error":   err.Code,
			"message": err.Message,
		})
	} else {
		fmt.Fprintln(r.stderr, err.Message)
	}

	return err.ExitCode
}

func (r *CommandRunner) mapCommandError(err error) cliError {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		switch apiErr.Code {
		case domain.ErrorCodeInvalidCredentials:
			return cliError{
				ExitCode: exitCodeAuth,
				Code:     apiErr.Code,
				Message:  "authentication failed",
			}
		case domain.ErrorCodeUnauthorized:
			return cliError{
				ExitCode: exitCodeAuth,
				Code:     apiErr.Code,
				Message:  "session expired",
			}
		case domain.ErrorCodeUsernameTaken:
			return cliError{
				ExitCode: exitCodeError,
				Code:     apiErr.Code,
				Message:  "username already exists",
			}
		case domain.ErrorCodeInvalidRequest:
			return cliError{
				ExitCode: exitCodeUsage,
				Code:     apiErr.Code,
				Message:  apiErr.Message,
			}
		case domain.ErrorCodeNotFound:
			return cliError{
				ExitCode: exitCodeError,
				Code:     apiErr.Code,
				Message:  "item not found",
			}
		case domain.ErrorCodeVersionConflict:
			return cliError{
				ExitCode: exitCodeVersionConflict,
				Code:     apiErr.Code,
				Message:  "version conflict",
			}
		default:
			message := strings.TrimSpace(apiErr.Message)
			if message == "" {
				message = "request failed"
			}

			return cliError{
				ExitCode: exitCodeError,
				Code:     apiErr.Code,
				Message:  message,
			}
		}
	}

	return cliError{
		ExitCode: exitCodeError,
		Code:     domain.ErrorCodeInternalError,
		Message:  err.Error(),
	}
}

func (r *CommandRunner) printUsage(w io.Writer) {
	fmt.Fprintln(w, "usage: gopherspass [global flags] <command> [command flags]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "global flags:")
	fmt.Fprintln(w, "  --server <url>       base server URL")
	fmt.Fprintln(w, "  --timeout <duration> request timeout")
	fmt.Fprintln(w, "  --output <format>    text or json")
	fmt.Fprintf(w, "  --insecure           disable TLS verification (requires %s=1)\n", insecureTLSEnvVar)
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "commands:")
	fmt.Fprintln(w, "  version    print client version information")
	fmt.Fprintln(w, "  register   register a new user")
	fmt.Fprintln(w, "  login      authenticate and save a session token")
	fmt.Fprintln(w, "  logout     revoke the current session and delete it locally")
	fmt.Fprintln(w, "  list       list encrypted items for the current user")
	fmt.Fprintln(w, "  get        decrypt and print a single item")
	fmt.Fprintln(w, "  add        create a new encrypted item")
	fmt.Fprintln(w, "  update     update an existing encrypted item")
	fmt.Fprintln(w, "  delete     delete an existing item")
}

func insecureTLSAllowedFromEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(insecureTLSEnvVar))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func newPasswordReader(stdin io.Reader, promptWriter io.Writer) func(string) (string, error) {
	return newPasswordReaderWith(stdin, promptWriter, isInteractiveTerminal, readPasswordFromTerminal)
}

func newPasswordReaderWith(
	stdin io.Reader,
	promptWriter io.Writer,
	terminalChecker func(*os.File) bool,
	terminalReader func(*os.File) (string, error),
) func(string) (string, error) {
	return func(prompt string) (string, error) {
		if promptWriter != nil && prompt != "" {
			if _, err := fmt.Fprint(promptWriter, prompt); err != nil {
				return "", err
			}
		}

		if file, ok := stdin.(*os.File); ok && terminalChecker != nil && terminalChecker(file) {
			password, err := terminalReader(file)
			if err == nil {
				if promptWriter != nil {
					_, _ = fmt.Fprintln(promptWriter)
				}
				return strings.TrimRight(password, "\r\n"), nil
			}
			if promptWriter != nil {
				_, _ = fmt.Fprintln(promptWriter)
			}
			if errors.Is(err, errTerminalNotSupported) {
				return "", errSecurePasswordInputUnavailable
			}
			return "", err
		}

		reader := bufio.NewReader(stdin)
		password, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			if promptWriter != nil {
				_, _ = fmt.Fprintln(promptWriter)
			}
			return "", err
		}
		if promptWriter != nil {
			_, _ = fmt.Fprintln(promptWriter)
		}

		return strings.TrimRight(password, "\r\n"), nil
	}
}

func normalizedOutput(output string) string {
	if strings.EqualFold(strings.TrimSpace(output), OutputJSON) {
		return OutputJSON
	}

	return OutputText
}

func writeJSON(w io.Writer, payload any) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(payload)
}
