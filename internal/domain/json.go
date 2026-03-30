package domain

import (
	"encoding/json"
	"errors"
	"io"
)

var ErrExtraJSONValues = errors.New("json input must contain a single JSON value")

func DecodeStrictJSON(reader io.Reader, target any) error {
	return decodeStrictJSON(reader, target)
}

func DecodeStrictJSONLimit(reader io.Reader, limit int64, target any) error {
	return decodeStrictJSON(io.LimitReader(reader, limit), target)
}

func decodeStrictJSON(reader io.Reader, target any) error {
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(target); err != nil {
		return err
	}

	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return ErrExtraJSONValues
		}

		return err
	}

	return nil
}
