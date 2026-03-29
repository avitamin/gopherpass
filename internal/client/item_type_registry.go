package client

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"iter"
	"os"
	"path/filepath"
	"strings"

	"github.com/avitamin/gopherspass/internal/domain"
)

type addItemParser func(r *CommandRunner, args []string, defaults commonFlags) (commonFlags, []byte, *cliError)

type itemTypeDescriptor struct {
	serverType  string
	parseAdd    addItemParser
	decode      func(item *itemView, plaintext []byte) error
	format      func(item itemView) iter.Seq[string]
	buildUpdate func(item itemView, flags updateItemFlags) ([]byte, error)
}

func supportedItemTypeDescriptors() map[string]itemTypeDescriptor {
	return map[string]itemTypeDescriptor{
		domain.ItemTypeLoginPassword: {
			serverType:  domain.ItemTypeLoginPassword,
			parseAdd:    parseAddLoginPassword,
			decode:      decodeLoginPasswordPayload,
			format:      formatLoginPasswordPayload,
			buildUpdate: buildUpdatedLoginPasswordPayload,
		},
		domain.ItemTypeText: {
			serverType:  domain.ItemTypeText,
			parseAdd:    parseAddText,
			decode:      decodeTextPayload,
			format:      formatTextPayload,
			buildUpdate: buildUpdatedTextPayload,
		},
		domain.ItemTypeBinary: {
			serverType:  domain.ItemTypeBinary,
			parseAdd:    parseAddFile,
			decode:      decodeBinaryPayload,
			format:      formatBinaryPayload,
			buildUpdate: buildUpdatedBinaryPayload,
		},
		domain.ItemTypeCard: {
			serverType:  domain.ItemTypeCard,
			parseAdd:    parseAddCard,
			decode:      decodeCardPayload,
			format:      formatCardPayload,
			buildUpdate: buildUpdatedCardPayload,
		},
	}
}

var itemTypeDescriptors = supportedItemTypeDescriptors()

var cliToServerItemType = map[string]string{
	cliItemTypeLoginPassword: domain.ItemTypeLoginPassword,
	cliItemTypeText:          domain.ItemTypeText,
	cliItemTypeFile:          domain.ItemTypeBinary,
	cliItemTypeCard:          domain.ItemTypeCard,
}

func descriptorForCLIType(cliType string) (itemTypeDescriptor, bool) {
	serverType, ok := cliToServerItemType[cliType]
	if !ok {
		return itemTypeDescriptor{}, false
	}

	descriptor, ok := itemTypeDescriptors[serverType]
	return descriptor, ok
}

func descriptorForServerType(itemType string) (itemTypeDescriptor, bool) {
	descriptor, ok := itemTypeDescriptors[itemType]
	return descriptor, ok
}

func parseAddLoginPassword(r *CommandRunner, args []string, defaults commonFlags) (commonFlags, []byte, *cliError) {
	var title string
	var login string
	var password string
	var meta string
	flags, err := parseCommandFlags("add "+cliItemTypeLoginPassword, args, defaults, func(set *flag.FlagSet) {
		set.StringVar(&title, "title", "", "title")
		set.StringVar(&login, "login", "", "login")
		set.StringVar(&password, "password", "", "password")
		set.StringVar(&meta, "meta", "", "meta")
	})
	if err != nil {
		return commonFlags{}, nil, &cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  err.Error(),
		}
	}
	if strings.TrimSpace(password) == "" {
		var cliErr *cliError
		password, cliErr = r.readSecret("item password: ", flags.output)
		if cliErr != nil {
			return commonFlags{}, nil, cliErr
		}
	}

	plaintext, err := json.Marshal(loginPasswordPayload{
		Title:    strings.TrimSpace(title),
		Login:    strings.TrimSpace(login),
		Password: password,
		Meta:     strings.TrimSpace(meta),
	})
	if err != nil {
		return commonFlags{}, nil, &cliError{
			ExitCode: exitCodeError,
			Code:     domain.ErrorCodeInternalError,
			Message:  "failed to encode item payload",
		}
	}
	if strings.TrimSpace(title) == "" || strings.TrimSpace(login) == "" || strings.TrimSpace(password) == "" {
		return commonFlags{}, nil, &cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  "title, login, and password are required",
		}
	}

	return flags, plaintext, nil
}

func parseAddText(_ *CommandRunner, args []string, defaults commonFlags) (commonFlags, []byte, *cliError) {
	var title string
	var content string
	var meta string
	flags, err := parseCommandFlags("add "+cliItemTypeText, args, defaults, func(set *flag.FlagSet) {
		set.StringVar(&title, "title", "", "title")
		set.StringVar(&content, "content", "", "content")
		set.StringVar(&meta, "meta", "", "meta")
	})
	if err != nil {
		return commonFlags{}, nil, &cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  err.Error(),
		}
	}
	if strings.TrimSpace(title) == "" || strings.TrimSpace(content) == "" {
		return commonFlags{}, nil, &cliError{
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
		return commonFlags{}, nil, &cliError{
			ExitCode: exitCodeError,
			Code:     domain.ErrorCodeInternalError,
			Message:  "failed to encode item payload",
		}
	}

	return flags, plaintext, nil
}

func parseAddCard(r *CommandRunner, args []string, defaults commonFlags) (commonFlags, []byte, *cliError) {
	var title string
	var number string
	var holder string
	var expiry string
	var cvv string
	var meta string
	flags, err := parseCommandFlags("add "+cliItemTypeCard, args, defaults, func(set *flag.FlagSet) {
		set.StringVar(&title, "title", "", "title")
		set.StringVar(&number, "number", "", "number")
		set.StringVar(&holder, "holder", "", "holder")
		set.StringVar(&expiry, "expiry", "", "expiry")
		set.StringVar(&cvv, "cvv", "", "cvv")
		set.StringVar(&meta, "meta", "", "meta")
	})
	if err != nil {
		return commonFlags{}, nil, &cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  err.Error(),
		}
	}
	if strings.TrimSpace(number) == "" {
		var cliErr *cliError
		number, cliErr = r.readSecret("card number: ", flags.output)
		if cliErr != nil {
			return commonFlags{}, nil, cliErr
		}
	}
	if strings.TrimSpace(cvv) == "" {
		var cliErr *cliError
		cvv, cliErr = r.readSecret("card cvv: ", flags.output)
		if cliErr != nil {
			return commonFlags{}, nil, cliErr
		}
	}
	if strings.TrimSpace(title) == "" || strings.TrimSpace(holder) == "" || strings.TrimSpace(expiry) == "" || strings.TrimSpace(number) == "" || strings.TrimSpace(cvv) == "" {
		return commonFlags{}, nil, &cliError{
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
		return commonFlags{}, nil, &cliError{
			ExitCode: exitCodeError,
			Code:     domain.ErrorCodeInternalError,
			Message:  "failed to encode item payload",
		}
	}

	return flags, plaintext, nil
}

func parseAddFile(_ *CommandRunner, args []string, defaults commonFlags) (commonFlags, []byte, *cliError) {
	var title string
	var filePath string
	var meta string
	flags, err := parseCommandFlags("add "+cliItemTypeFile, args, defaults, func(set *flag.FlagSet) {
		set.StringVar(&title, "title", "", "title")
		set.StringVar(&filePath, "path", "", "path")
		set.StringVar(&meta, "meta", "", "meta")
	})
	if err != nil {
		return commonFlags{}, nil, &cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  err.Error(),
		}
	}
	if strings.TrimSpace(title) == "" || strings.TrimSpace(filePath) == "" {
		return commonFlags{}, nil, &cliError{
			ExitCode: exitCodeUsage,
			Code:     domain.ErrorCodeInvalidRequest,
			Message:  "title and path are required",
		}
	}

	fileBytes, err := os.ReadFile(filePath)
	if err != nil {
		return commonFlags{}, nil, &cliError{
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
		return commonFlags{}, nil, &cliError{
			ExitCode: exitCodeError,
			Code:     domain.ErrorCodeInternalError,
			Message:  "failed to encode item payload",
		}
	}

	return flags, plaintext, nil
}

func decodeLoginPasswordPayload(item *itemView, plaintext []byte) error {
	var payload loginPasswordPayload
	if err := json.Unmarshal(plaintext, &payload); err != nil {
		return err
	}
	item.Title = payload.Title
	item.Login = payload.Login
	item.Password = payload.Password
	item.Meta = payload.Meta
	return nil
}

func formatLoginPasswordPayload(item itemView) iter.Seq[string] {
	return func(yield func(string) bool) {
		if !yield(fmt.Sprintf("title: %s", item.Title)) {
			return
		}
		if !yield(fmt.Sprintf("login: %s", item.Login)) {
			return
		}
		if !yield(fmt.Sprintf("password: %s", item.Password)) {
			return
		}
		if item.Meta != "" && !yield(fmt.Sprintf("meta: %s", item.Meta)) {
			return
		}
	}
}

func buildUpdatedLoginPasswordPayload(item itemView, flags updateItemFlags) ([]byte, error) {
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
}

func decodeTextPayload(item *itemView, plaintext []byte) error {
	var payload textPayload
	if err := json.Unmarshal(plaintext, &payload); err != nil {
		return err
	}
	item.Title = payload.Title
	item.Content = payload.Content
	item.Meta = payload.Meta
	return nil
}

func formatTextPayload(item itemView) iter.Seq[string] {
	return func(yield func(string) bool) {
		if !yield(fmt.Sprintf("title: %s", item.Title)) {
			return
		}
		if !yield(fmt.Sprintf("content: %s", item.Content)) {
			return
		}
		if item.Meta != "" && !yield(fmt.Sprintf("meta: %s", item.Meta)) {
			return
		}
	}
}

func buildUpdatedTextPayload(item itemView, flags updateItemFlags) ([]byte, error) {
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
}

func decodeBinaryPayload(item *itemView, plaintext []byte) error {
	var payload binaryPayload
	if err := json.Unmarshal(plaintext, &payload); err != nil {
		return err
	}
	item.Title = payload.Title
	item.Filename = payload.Filename
	item.Data = payload.Data
	item.Meta = payload.Meta
	return nil
}

func formatBinaryPayload(item itemView) iter.Seq[string] {
	return func(yield func(string) bool) {
		if !yield(fmt.Sprintf("title: %s", item.Title)) {
			return
		}
		if !yield(fmt.Sprintf("filename: %s", item.Filename)) {
			return
		}
		if !yield(fmt.Sprintf("data: %s", item.Data)) {
			return
		}
		if item.Meta != "" && !yield(fmt.Sprintf("meta: %s", item.Meta)) {
			return
		}
	}
}

func buildUpdatedBinaryPayload(item itemView, flags updateItemFlags) ([]byte, error) {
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
}

func decodeCardPayload(item *itemView, plaintext []byte) error {
	var payload cardPayload
	if err := json.Unmarshal(plaintext, &payload); err != nil {
		return err
	}
	item.Title = payload.Title
	item.Number = payload.Number
	item.Holder = payload.Holder
	item.Expiry = payload.Expiry
	item.CVV = payload.CVV
	item.Meta = payload.Meta
	return nil
}

func formatCardPayload(item itemView) iter.Seq[string] {
	return func(yield func(string) bool) {
		if !yield(fmt.Sprintf("title: %s", item.Title)) {
			return
		}
		if !yield(fmt.Sprintf("number: %s", item.Number)) {
			return
		}
		if !yield(fmt.Sprintf("holder: %s", item.Holder)) {
			return
		}
		if !yield(fmt.Sprintf("expiry: %s", item.Expiry)) {
			return
		}
		if !yield(fmt.Sprintf("cvv: %s", item.CVV)) {
			return
		}
		if item.Meta != "" && !yield(fmt.Sprintf("meta: %s", item.Meta)) {
			return
		}
	}
}

func buildUpdatedCardPayload(item itemView, flags updateItemFlags) ([]byte, error) {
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
}
