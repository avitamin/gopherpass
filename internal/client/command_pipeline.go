package client

import (
	"flag"
	"strings"

	"github.com/avitamin/gopherspass/internal/domain"
)

func usageCLIError(message string) *cliError {
	return &cliError{
		ExitCode: exitCodeUsage,
		Code:     domain.ErrorCodeInvalidRequest,
		Message:  message,
	}
}

func internalCLIError(message string) *cliError {
	return &cliError{
		ExitCode: exitCodeError,
		Code:     domain.ErrorCodeInternalError,
		Message:  message,
	}
}

func authCLIError(message string) *cliError {
	return &cliError{
		ExitCode: exitCodeAuth,
		Code:     domain.ErrorCodeUnauthorized,
		Message:  message,
	}
}

func requiredValueCLIError(value, field string) *cliError {
	if strings.TrimSpace(value) == "" {
		return usageCLIError(field + " is required")
	}

	return nil
}

func (r *CommandRunner) parseCLICommand(command string, args []string, defaults commonFlags, bind func(*flag.FlagSet)) (commonFlags, string, *cliError) {
	requested := requestedOutput(args, defaults.output)
	flags, err := parseCommandFlags(command, args, defaults, bind)
	if err != nil {
		return commonFlags{}, requested, usageCLIError(err.Error())
	}

	return flags, requested, nil
}

func (r *CommandRunner) runServerCommand(
	command string,
	args []string,
	defaults commonFlags,
	bind func(*flag.FlagSet),
	validate func(commonFlags) *cliError,
	run func(commonFlags, *Client) int,
) int {
	flags, requested, cliErr := r.parseCLICommand(command, args, defaults, bind)
	if cliErr != nil {
		return r.fail(requested, *cliErr)
	}
	if validate != nil {
		if cliErr := validate(flags); cliErr != nil {
			return r.fail(flags.output, *cliErr)
		}
	}

	apiClient, cliErr := r.newCommandAPIClient(flags)
	if cliErr != nil {
		return r.fail(flags.output, *cliErr)
	}

	return run(flags, apiClient)
}

func (r *CommandRunner) runAuthenticatedCommand(
	command string,
	args []string,
	defaults commonFlags,
	bind func(*flag.FlagSet),
	validate func(commonFlags) *cliError,
	run func(commonFlags, *Client, *SessionContext) int,
) int {
	flags, requested, cliErr := r.parseCLICommand(command, args, defaults, bind)
	if cliErr != nil {
		return r.fail(requested, *cliErr)
	}
	if validate != nil {
		if cliErr := validate(flags); cliErr != nil {
			return r.fail(flags.output, *cliErr)
		}
	}

	apiClient, session, cliErr := r.newAuthenticatedClient(flags)
	if cliErr != nil {
		return r.fail(flags.output, *cliErr)
	}

	return run(flags, apiClient, session)
}
