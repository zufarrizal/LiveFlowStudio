package main

import "errors"

var errConfigNotFound = errors.New("admin configuration not found")

type adminCredential struct {
	ProjectURL string `json:"project_url"`
	SecretKey  string `json:"secret_key"`
}

type configVault interface {
	Load() (adminCredential, error)
	Save(adminCredential) error
	Delete() error
}
