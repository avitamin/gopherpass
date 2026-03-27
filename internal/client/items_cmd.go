package client

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"strings"

	appcrypto "github.com/avitamin/gopherspass/internal/crypto"
	"github.com/avitamin/gopherspass/internal/domain"
)

const (
	cliItemTypeLoginPassword = "login-password"
	cliItemTypeText          = "text"
	cliItemTypeCard          = "card"
	cliItemTypeFile          = "file"
)

type optionalString struct {
	value string
	set   bool
}

func (s *optionalString) String() string {
	if s == nil {
		return ""
	}

	return s.value
}

func (s *optionalString) Set(value string) error {
	s.value = value
	s.set = true
	return nil
}

type updateItemFlags struct {
	id       string
	title    optionalString
	login    optionalString
	password optionalString
	meta     optionalString
	content  optionalString
	number   optionalString
	holder   optionalString
	expiry   optionalString
	cvv      optionalString
	path     optionalString
}

func (f updateItemFlags) hasChanges() bool {
	return f.title.set ||
		f.login.set ||
		f.password.set ||
		f.meta.set ||
		f.content.set ||
		f.number.set ||
		f.holder.set ||
		f.expiry.set ||
		f.cvv.set ||
		f.path.set
}

func (r *CommandRunner) runList(args []string, defaults commonFlags) int {
	requestedOutput := requestedOutput(args, defaults.output)
	flags, err := parseCommandFlags("list", args, defaults, nil)
	if err != nil {
		return r.fail(requestedOutput, cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  err.Error(),
		})
	}

	apiClient, _, cliErr := r.newAuthenticatedClient(flags)
	if cliErr != nil {
		return r.fail(flags.output, *cliErr)
	}

	response, err := apiClient.ListItems(context.Background())
	if err != nil {
		return r.fail(flags.output, r.mapCommandError(err))
	}

	return r.writeOutput(flags.output, response, formatListItemsText(response.Items))
}

func (r *CommandRunner) runGet(args []string, defaults commonFlags) int {
	var itemID string
	requestedOutput := requestedOutput(args, defaults.output)
	flags, err := parseCommandFlags("get", args, defaults, func(set *flag.FlagSet) {
		set.StringVar(&itemID, "id", "", "item id")
	})
	if err != nil {
		return r.fail(requestedOutput, cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  err.Error(),
		})
	}
	if strings.TrimSpace(itemID) == "" {
		return r.fail(flags.output, cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  "item id is required",
		})
	}

	apiClient, session, cliErr := r.newAuthenticatedClient(flags)
	if cliErr != nil {
		return r.fail(flags.output, *cliErr)
	}

	password, cliErr := r.readSecret("master password: ", flags.output)
	if cliErr != nil {
		return r.fail(flags.output, *cliErr)
	}

	envelope, err := apiClient.GetItem(context.Background(), itemID)
	if err != nil {
		return r.fail(flags.output, r.mapCommandError(err))
	}

	item, cliErr := decryptItemWithPassword(session.EncryptionMetadata, envelope, password)
	if cliErr != nil {
		return r.fail(flags.output, *cliErr)
	}

	return r.writeOutput(flags.output, item, formatItemText(item))
}

func (r *CommandRunner) runAdd(args []string, defaults commonFlags) int {
	requestedOutput := requestedOutput(args, defaults.output)
	if len(args) == 0 {
		return r.fail(requestedOutput, cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  "item type is required",
		})
	}

	cliType := strings.TrimSpace(args[0])
	commandArgs := args[1:]
	flags, payloadBytes, serverType, cliErr := r.parseAddCommand(cliType, commandArgs, defaults)
	if cliErr != nil {
		return r.fail(requestedOutput, *cliErr)
	}

	apiClient, session, authErr := r.newAuthenticatedClient(flags)
	if authErr != nil {
		return r.fail(flags.output, *authErr)
	}

	password, cliErr := r.readSecret("master password: ", flags.output)
	if cliErr != nil {
		return r.fail(flags.output, *cliErr)
	}

	ciphertext, nonce, cliErr := encryptItemPayload(session.EncryptionMetadata, password, payloadBytes)
	if cliErr != nil {
		return r.fail(flags.output, *cliErr)
	}

	response, err := apiClient.CreateItem(context.Background(), domain.CreateItemRequest{
		Type:       serverType,
		Ciphertext: ciphertext,
		Nonce:      nonce,
	})
	if err != nil {
		return r.fail(flags.output, r.mapCommandError(err))
	}

	return r.writeOutput(flags.output, newCreatedItemOutput(response), formatCreatedItemText(response.ID, response.Version))
}

func (r *CommandRunner) runUpdate(args []string, defaults commonFlags) int {
	var update updateItemFlags
	requestedOutput := requestedOutput(args, defaults.output)
	flags, err := parseCommandFlags("update", args, defaults, func(set *flag.FlagSet) {
		set.StringVar(&update.id, "id", "", "item id")
		set.Var(&update.title, "title", "title")
		set.Var(&update.login, "login", "login")
		set.Var(&update.password, "password", "password")
		set.Var(&update.meta, "meta", "meta")
		set.Var(&update.content, "content", "content")
		set.Var(&update.number, "number", "number")
		set.Var(&update.holder, "holder", "holder")
		set.Var(&update.expiry, "expiry", "expiry")
		set.Var(&update.cvv, "cvv", "cvv")
		set.Var(&update.path, "path", "path")
	})
	if err != nil {
		return r.fail(requestedOutput, cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  err.Error(),
		})
	}
	if strings.TrimSpace(update.id) == "" {
		return r.fail(flags.output, cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  "item id is required",
		})
	}
	if !update.hasChanges() {
		return r.fail(flags.output, cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  "at least one field must be provided",
		})
	}

	apiClient, session, cliErr := r.newAuthenticatedClient(flags)
	if cliErr != nil {
		return r.fail(flags.output, *cliErr)
	}

	password, cliErr := r.readSecret("master password: ", flags.output)
	if cliErr != nil {
		return r.fail(flags.output, *cliErr)
	}

	envelope, err := apiClient.GetItem(context.Background(), update.id)
	if err != nil {
		return r.fail(flags.output, r.mapCommandError(err))
	}

	item, cliErr := decryptItemWithPassword(session.EncryptionMetadata, envelope, password)
	if cliErr != nil {
		return r.fail(flags.output, *cliErr)
	}

	plaintext, err := buildUpdatedPayload(item, update)
	if err != nil {
		return r.fail(flags.output, cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  err.Error(),
		})
	}

	ciphertext, nonce, cliErr := encryptItemPayload(session.EncryptionMetadata, password, plaintext)
	if cliErr != nil {
		return r.fail(flags.output, *cliErr)
	}

	response, err := apiClient.UpdateItem(context.Background(), update.id, domain.UpdateItemRequest{
		Type:       item.Type,
		Ciphertext: ciphertext,
		Nonce:      nonce,
		Version:    item.Version,
	})
	if err != nil {
		return r.fail(flags.output, r.mapCommandError(err))
	}

	return r.writeOutput(flags.output, newUpdatedItemOutput(response), formatUpdatedItemText(response.ID, response.Version))
}

func (r *CommandRunner) runDelete(args []string, defaults commonFlags) int {
	var itemID string
	var version int64
	requestedOutput := requestedOutput(args, defaults.output)
	flags, err := parseCommandFlags("delete", args, defaults, func(set *flag.FlagSet) {
		set.StringVar(&itemID, "id", "", "item id")
		set.Int64Var(&version, "version", 0, "item version")
	})
	if err != nil {
		return r.fail(requestedOutput, cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  err.Error(),
		})
	}
	if strings.TrimSpace(itemID) == "" {
		return r.fail(flags.output, cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  "item id is required",
		})
	}
	if version < 1 {
		return r.fail(flags.output, cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  "item version is required",
		})
	}

	apiClient, _, cliErr := r.newAuthenticatedClient(flags)
	if cliErr != nil {
		return r.fail(flags.output, *cliErr)
	}

	if err := apiClient.DeleteItem(context.Background(), itemID, version); err != nil {
		return r.fail(flags.output, r.mapCommandError(err))
	}

	return r.writeOutput(flags.output, newDeletedItemOutput(itemID), formatDeletedItemText())
}

func (r *CommandRunner) parseAddCommand(cliType string, args []string, defaults commonFlags) (commonFlags, []byte, string, *cliError) {
	descriptor, ok := descriptorForCLIType(cliType)
	if !ok || descriptor.parseAdd == nil {
		return commonFlags{}, nil, "", &cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  fmt.Sprintf("unsupported item type: %s", cliType),
		}
	}

	flags, plaintext, cliErr := descriptor.parseAdd(r, args, defaults)
	if cliErr != nil {
		return commonFlags{}, nil, "", cliErr
	}

	return flags, plaintext, descriptor.serverType, nil
}

func (r *CommandRunner) newAuthenticatedClient(flags commonFlags) (*Client, *SessionContext, *cliError) {
	sessionState, err := r.sessionStore.Read()
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			return nil, nil, &cliError{
				ExitCode: exitCodeAuth,
				Code:     domain.ErrorCodeUnauthorized,
				Message:  "no active session",
			}
		}

		return nil, nil, &cliError{
			ExitCode: exitCodeError,
			Code:     domain.ErrorCodeInternalError,
			Message:  "failed to read session",
		}
	}

	sessionContext, err := sessionState.Context()
	if err != nil {
		return nil, nil, &cliError{
			ExitCode: exitCodeError,
			Code:     domain.ErrorCodeInternalError,
			Message:  err.Error(),
		}
	}
	if sessionContext.EncryptionMetadata != (domain.EncryptionMetadata{}) {
		if err := validateEncryptionMetadata(sessionContext.EncryptionMetadata); err != nil {
			return nil, nil, &cliError{
				ExitCode: exitCodeError,
				Code:     domain.ErrorCodeInternalError,
				Message:  err.Error(),
			}
		}
	}

	if err := validateAuthenticatedServerOverride(sessionContext.ServerURL, flags.server); err != nil {
		return nil, nil, &cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  err.Error(),
		}
	}

	apiClient, err := r.newAPIClient(commonFlags{
		server:   sessionContext.ServerURL,
		timeout:  flags.timeout,
		output:   flags.output,
		insecure: flags.insecure,
	}, sessionContext.Token)
	if err != nil {
		return nil, nil, &cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  err.Error(),
		}
	}

	return apiClient, &sessionContext, nil
}

func validateAuthenticatedServerOverride(sessionServerURL, overrideServerURL string) error {
	overrideServerURL = strings.TrimSpace(overrideServerURL)
	if overrideServerURL == "" {
		return nil
	}

	if canonicalServerURL(sessionServerURL) != canonicalServerURL(overrideServerURL) {
		return errors.New("server override must match active session server")
	}

	return nil
}

func (r *CommandRunner) readSecret(prompt string, _ string) (string, *cliError) {
	value, err := r.passwordReader(prompt)
	if err != nil {
		return "", &cliError{
			ExitCode: exitCodeError,
			Code:     domain.ErrorCodeInternalError,
			Message:  "failed to read password",
		}
	}

	return value, nil
}

func decryptItemWithPassword(metadata domain.EncryptionMetadata, envelope *domain.ItemEnvelope, password string) (itemView, *cliError) {
	key, err := deriveSessionEncryptionKey(metadata, password)
	if err != nil {
		return itemView{}, &cliError{
			ExitCode: exitCodeError,
			Code:     domain.ErrorCodeInternalError,
			Message:  "failed to derive encryption key",
		}
	}

	plaintext, err := appcrypto.DecryptEnvelope(envelope.Ciphertext, envelope.Nonce, key)
	if err != nil {
		return itemView{}, &cliError{
			ExitCode: exitCodeDecrypt,
			Code:     domain.ErrorCodeInternalError,
			Message:  "decryption failed",
		}
	}

	item, err := decodeItemView(envelope, plaintext)
	if err != nil {
		return itemView{}, &cliError{
			ExitCode: exitCodeError,
			Code:     domain.ErrorCodeInternalError,
			Message:  "invalid server response",
		}
	}

	return item, nil
}

func encryptItemPayload(metadata domain.EncryptionMetadata, password string, plaintext []byte) (string, string, *cliError) {
	key, err := deriveSessionEncryptionKey(metadata, password)
	if err != nil {
		return "", "", &cliError{
			ExitCode: exitCodeError,
			Code:     domain.ErrorCodeInternalError,
			Message:  "failed to derive encryption key",
		}
	}

	ciphertext, nonce, err := appcrypto.EncryptEnvelope(plaintext, key)
	if err != nil {
		return "", "", &cliError{
			ExitCode: exitCodeError,
			Code:     domain.ErrorCodeInternalError,
			Message:  "failed to encrypt item",
		}
	}

	return ciphertext, nonce, nil
}

func deriveSessionEncryptionKey(metadata domain.EncryptionMetadata, password string) ([]byte, error) {
	if err := validateEncryptionMetadata(metadata); err != nil {
		return nil, err
	}

	return appcrypto.DeriveKey(password, metadata.Salt)
}

func validateEncryptionMetadata(metadata domain.EncryptionMetadata) error {
	if metadata.Version != domain.EncryptionMetadataVersionV1 {
		return errors.New("unsupported encryption metadata version")
	}
	if strings.TrimSpace(metadata.Salt) == "" {
		return errors.New("encryption metadata salt is required")
	}

	return nil
}

func canonicalServerURL(rawURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return strings.TrimSpace(rawURL)
	}

	scheme := strings.ToLower(parsed.Scheme)
	host := strings.ToLower(parsed.Host)
	cleanPath := strings.TrimRight(parsed.EscapedPath(), "/")
	if cleanPath == "" {
		cleanPath = "/"
	}

	return scheme + "://" + host + cleanPath
}

func decodeItemView(envelope *domain.ItemEnvelope, plaintext []byte) (itemView, error) {
	if envelope == nil {
		return itemView{}, errors.New("nil item envelope")
	}

	item := itemView{
		ID:        envelope.ID,
		Type:      envelope.Type,
		Version:   envelope.Version,
		CreatedAt: envelope.CreatedAt,
		UpdatedAt: envelope.UpdatedAt,
	}

	descriptor, ok := descriptorForServerType(envelope.Type)
	if !ok || descriptor.decode == nil {
		return itemView{}, fmt.Errorf("unsupported item type: %s", envelope.Type)
	}

	if err := descriptor.decode(&item, plaintext); err != nil {
		return itemView{}, err
	}

	return item, nil
}

func buildUpdatedPayload(item itemView, flags updateItemFlags) ([]byte, error) {
	descriptor, ok := descriptorForServerType(item.Type)
	if !ok || descriptor.buildUpdate == nil {
		return nil, fmt.Errorf("unsupported item type: %s", item.Type)
	}

	return descriptor.buildUpdate(item, flags)
}
