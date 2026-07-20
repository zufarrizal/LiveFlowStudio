//go:build windows

// Package wincredstore centralizes raw Windows Credential Manager access.
// Callers remain responsible for target names, serialization, and domain errors.
package wincredstore

import (
	"errors"

	"github.com/danieljoos/wincred"
)

var ErrNotFound = errors.New("Windows credential was not found")

type Credential struct {
	Username string
	Comment  string
	Value    []byte
}

func Load(target string) (Credential, error) {
	stored, err := wincred.GetGenericCredential(target)
	if errors.Is(err, wincred.ErrElementNotFound) {
		return Credential{}, ErrNotFound
	}
	if err != nil {
		return Credential{}, err
	}
	return Credential{
		Username: stored.UserName,
		Comment:  stored.Comment,
		Value:    append([]byte(nil), stored.CredentialBlob...),
	}, nil
}

func Save(target, username, comment string, value []byte) error {
	stored := wincred.NewGenericCredential(target)
	stored.UserName = username
	stored.CredentialBlob = append([]byte(nil), value...)
	stored.Persist = wincred.PersistLocalMachine
	stored.Comment = comment
	return stored.Write()
}

func Delete(target string) error {
	stored, err := wincred.GetGenericCredential(target)
	if errors.Is(err, wincred.ErrElementNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return stored.Delete()
}
