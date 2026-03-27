package client

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	sharedconfig "github.com/avitamin/gopherspass/internal/config"
)

type commonFlags struct {
	server   string
	timeout  time.Duration
	output   string
	insecure bool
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

func insecureTLSAllowedFromEnv() bool {
	switch strings.ToLower(sharedconfig.GetTrimmed(os.Getenv, sharedconfig.EnvAllowInsecureTLS)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
