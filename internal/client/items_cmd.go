package client

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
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
	switch cliType {
	case cliItemTypeLoginPassword:
		var title string
		var login string
		var password string
		var meta string
		flags, err := parseCommandFlags("add "+cliType, args, defaults, func(set *flag.FlagSet) {
			set.StringVar(&title, "title", "", "title")
			set.StringVar(&login, "login", "", "login")
			set.StringVar(&password, "password", "", "password")
			set.StringVar(&meta, "meta", "", "meta")
		})
		if err != nil {
			return commonFlags{}, nil, "", &cliError{
				ExitCode: exitCodeUsage,
				Code:     domain.ErrorCodeInvalidRequest,
				Message:  err.Error(),
			}
		}
		if strings.TrimSpace(password) == "" {
			var cliErr *cliError
			password, cliErr = r.readSecret("item password: ", flags.output)
			if cliErr != nil {
				return commonFlags{}, nil, "", cliErr
			}
		}

		plaintext, err := json.Marshal(loginPasswordPayload{
			Title:    strings.TrimSpace(title),
			Login:    strings.TrimSpace(login),
			Password: password,
			Meta:     strings.TrimSpace(meta),
		})
		if err != nil {
			return commonFlags{}, nil, "", &cliError{
				ExitCode: exitCodeError,
				Code:     domain.ErrorCodeInternalError,
				Message:  "failed to encode item payload",
			}
		}
		if strings.TrimSpace(title) == "" || strings.TrimSpace(login) == "" || strings.TrimSpace(password) == "" {
			return commonFlags{}, nil, "", &cliError{
				ExitCode: exitCodeUsage,
				Code:     domain.ErrorCodeInvalidRequest,
				Message:  "title, login, and password are required",
			}
		}

		return flags, plaintext, domain.ItemTypeLoginPassword, nil
	case cliItemTypeText:
		var title string
		var content string
		var meta string
		flags, err := parseCommandFlags("add "+cliType, args, defaults, func(set *flag.FlagSet) {
			set.StringVar(&title, "title", "", "title")
			set.StringVar(&content, "content", "", "content")
			set.StringVar(&meta, "meta", "", "meta")
		})
		if err != nil {
			return commonFlags{}, nil, "", &cliError{
				ExitCode: exitCodeUsage,
				Code:     domain.ErrorCodeInvalidRequest,
				Message:  err.Error(),
			}
		}
		if strings.TrimSpace(title) == "" || strings.TrimSpace(content) == "" {
			return commonFlags{}, nil, "", &cliError{
				ExitCode: exitCodeUsage,
				Code:     domain.ErrorCodeInvalidRequest,
				Message:  "title and content are required",
			}
		}

		plaintext, err := json.Marshal(textPayload{
			Title:   strings.TrimSpace(title),
			Content: content,
			Meta:    strings.TrimSpace(meta),
		})
		if err != nil {
			return commonFlags{}, nil, "", &cliError{
				ExitCode: exitCodeError,
				Code:     domain.ErrorCodeInternalError,
				Message:  "failed to encode item payload",
			}
		}

		return flags, plaintext, domain.ItemTypeText, nil
	case cliItemTypeCard:
		var title string
		var number string
		var holder string
		var expiry string
		var cvv string
		var meta string
		flags, err := parseCommandFlags("add "+cliType, args, defaults, func(set *flag.FlagSet) {
			set.StringVar(&title, "title", "", "title")
			set.StringVar(&number, "number", "", "number")
			set.StringVar(&holder, "holder", "", "holder")
			set.StringVar(&expiry, "expiry", "", "expiry")
			set.StringVar(&cvv, "cvv", "", "cvv")
			set.StringVar(&meta, "meta", "", "meta")
		})
		if err != nil {
			return commonFlags{}, nil, "", &cliError{
				ExitCode: exitCodeUsage,
				Code:     domain.ErrorCodeInvalidRequest,
				Message:  err.Error(),
			}
		}
		if strings.TrimSpace(number) == "" {
			var cliErr *cliError
			number, cliErr = r.readSecret("card number: ", flags.output)
			if cliErr != nil {
				return commonFlags{}, nil, "", cliErr
			}
		}
		if strings.TrimSpace(cvv) == "" {
			var cliErr *cliError
			cvv, cliErr = r.readSecret("card cvv: ", flags.output)
			if cliErr != nil {
				return commonFlags{}, nil, "", cliErr
			}
		}
		if strings.TrimSpace(title) == "" || strings.TrimSpace(holder) == "" || strings.TrimSpace(expiry) == "" || strings.TrimSpace(number) == "" || strings.TrimSpace(cvv) == "" {
			return commonFlags{}, nil, "", &cliError{
				ExitCode: exitCodeUsage,
				Code:     domain.ErrorCodeInvalidRequest,
				Message:  "title, number, holder, expiry, and cvv are required",
			}
		}

		plaintext, err := json.Marshal(cardPayload{
			Title:  strings.TrimSpace(title),
			Number: number,
			Holder: strings.TrimSpace(holder),
			Expiry: strings.TrimSpace(expiry),
			CVV:    cvv,
			Meta:   strings.TrimSpace(meta),
		})
		if err != nil {
			return commonFlags{}, nil, "", &cliError{
				ExitCode: exitCodeError,
				Code:     domain.ErrorCodeInternalError,
				Message:  "failed to encode item payload",
			}
		}

		return flags, plaintext, domain.ItemTypeCard, nil
	case cliItemTypeFile:
		var title string
		var filePath string
		var meta string
		flags, err := parseCommandFlags("add "+cliType, args, defaults, func(set *flag.FlagSet) {
			set.StringVar(&title, "title", "", "title")
			set.StringVar(&filePath, "path", "", "path")
			set.StringVar(&meta, "meta", "", "meta")
		})
		if err != nil {
			return commonFlags{}, nil, "", &cliError{
				ExitCode: exitCodeUsage,
				Code:     domain.ErrorCodeInvalidRequest,
				Message:  err.Error(),
			}
		}
		if strings.TrimSpace(title) == "" || strings.TrimSpace(filePath) == "" {
			return commonFlags{}, nil, "", &cliError{
				ExitCode: exitCodeUsage,
				Code:     domain.ErrorCodeInvalidRequest,
				Message:  "title and path are required",
			}
		}

		fileBytes, err := os.ReadFile(filePath)
		if err != nil {
			return commonFlags{}, nil, "", &cliError{
				ExitCode: exitCodeError,
				Code:     domain.ErrorCodeInternalError,
				Message:  "failed to read file",
			}
		}

		plaintext, err := json.Marshal(binaryPayload{
			Title:    strings.TrimSpace(title),
			Filename: filepath.Base(filePath),
			Data:     base64.StdEncoding.EncodeToString(fileBytes),
			Meta:     strings.TrimSpace(meta),
		})
		if err != nil {
			return commonFlags{}, nil, "", &cliError{
				ExitCode: exitCodeError,
				Code:     domain.ErrorCodeInternalError,
				Message:  "failed to encode item payload",
			}
		}

		return flags, plaintext, domain.ItemTypeBinary, nil
	default:
		return commonFlags{}, nil, "", &cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  fmt.Sprintf("unsupported item type: %s", cliType),
		}
	}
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

	switch envelope.Type {
	case domain.ItemTypeLoginPassword:
		var payload loginPasswordPayload
		if err := json.Unmarshal(plaintext, &payload); err != nil {
			return itemView{}, err
		}
		item.Title = payload.Title
		item.Login = payload.Login
		item.Password = payload.Password
		item.Meta = payload.Meta
	case domain.ItemTypeText:
		var payload textPayload
		if err := json.Unmarshal(plaintext, &payload); err != nil {
			return itemView{}, err
		}
		item.Title = payload.Title
		item.Content = payload.Content
		item.Meta = payload.Meta
	case domain.ItemTypeBinary:
		var payload binaryPayload
		if err := json.Unmarshal(plaintext, &payload); err != nil {
			return itemView{}, err
		}
		item.Title = payload.Title
		item.Filename = payload.Filename
		item.Data = payload.Data
		item.Meta = payload.Meta
	case domain.ItemTypeCard:
		var payload cardPayload
		if err := json.Unmarshal(plaintext, &payload); err != nil {
			return itemView{}, err
		}
		item.Title = payload.Title
		item.Number = payload.Number
		item.Holder = payload.Holder
		item.Expiry = payload.Expiry
		item.CVV = payload.CVV
		item.Meta = payload.Meta
	default:
		return itemView{}, fmt.Errorf("unsupported item type: %s", envelope.Type)
	}

	return item, nil
}

func buildUpdatedPayload(item itemView, flags updateItemFlags) ([]byte, error) {
	switch item.Type {
	case domain.ItemTypeLoginPassword:
		payload := loginPasswordPayload{
			Title:    item.Title,
			Login:    item.Login,
			Password: item.Password,
			Meta:     item.Meta,
		}
		if flags.title.set {
			payload.Title = flags.title.value
		}
		if flags.login.set {
			payload.Login = flags.login.value
		}
		if flags.password.set {
			payload.Password = flags.password.value
		}
		if flags.meta.set {
			payload.Meta = flags.meta.value
		}
		if strings.TrimSpace(payload.Title) == "" || strings.TrimSpace(payload.Login) == "" || strings.TrimSpace(payload.Password) == "" {
			return nil, errors.New("title, login, and password are required")
		}
		return json.Marshal(payload)
	case domain.ItemTypeText:
		payload := textPayload{
			Title:   item.Title,
			Content: item.Content,
			Meta:    item.Meta,
		}
		if flags.title.set {
			payload.Title = flags.title.value
		}
		if flags.content.set {
			payload.Content = flags.content.value
		}
		if flags.meta.set {
			payload.Meta = flags.meta.value
		}
		if strings.TrimSpace(payload.Title) == "" || strings.TrimSpace(payload.Content) == "" {
			return nil, errors.New("title and content are required")
		}
		return json.Marshal(payload)
	case domain.ItemTypeBinary:
		payload := binaryPayload{
			Title:    item.Title,
			Filename: item.Filename,
			Data:     item.Data,
			Meta:     item.Meta,
		}
		if flags.title.set {
			payload.Title = flags.title.value
		}
		if flags.meta.set {
			payload.Meta = flags.meta.value
		}
		if flags.path.set {
			if strings.TrimSpace(flags.path.value) == "" {
				return nil, errors.New("path is required")
			}
			fileBytes, err := os.ReadFile(flags.path.value)
			if err != nil {
				return nil, fmt.Errorf("read file: %w", err)
			}
			payload.Filename = filepath.Base(flags.path.value)
			payload.Data = base64.StdEncoding.EncodeToString(fileBytes)
		}
		if strings.TrimSpace(payload.Title) == "" || strings.TrimSpace(payload.Filename) == "" || strings.TrimSpace(payload.Data) == "" {
			return nil, errors.New("title, filename, and data are required")
		}
		return json.Marshal(payload)
	case domain.ItemTypeCard:
		payload := cardPayload{
			Title:  item.Title,
			Number: item.Number,
			Holder: item.Holder,
			Expiry: item.Expiry,
			CVV:    item.CVV,
			Meta:   item.Meta,
		}
		if flags.title.set {
			payload.Title = flags.title.value
		}
		if flags.number.set {
			payload.Number = flags.number.value
		}
		if flags.holder.set {
			payload.Holder = flags.holder.value
		}
		if flags.expiry.set {
			payload.Expiry = flags.expiry.value
		}
		if flags.cvv.set {
			payload.CVV = flags.cvv.value
		}
		if flags.meta.set {
			payload.Meta = flags.meta.value
		}
		if strings.TrimSpace(payload.Title) == "" || strings.TrimSpace(payload.Number) == "" || strings.TrimSpace(payload.Holder) == "" || strings.TrimSpace(payload.Expiry) == "" || strings.TrimSpace(payload.CVV) == "" {
			return nil, errors.New("title, number, holder, expiry, and cvv are required")
		}
		return json.Marshal(payload)
	default:
		return nil, fmt.Errorf("unsupported item type: %s", item.Type)
	}
}
