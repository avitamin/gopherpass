package client

import "github.com/avitamin/gopherspass/internal/domain"

type SessionContext struct {
	Token              string
	ServerURL          string
	EncryptionMetadata domain.EncryptionMetadata
}

func (s Session) Context() (SessionContext, error) {
	if err := validateSession(s); err != nil {
		return SessionContext{}, err
	}

	return SessionContext{
		Token:              s.Token,
		ServerURL:          s.ServerURL,
		EncryptionMetadata: s.EncryptionMetadata,
	}, nil
}
