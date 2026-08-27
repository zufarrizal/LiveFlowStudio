package main

import "time"

type AdminConfigState struct {
	ProjectURL string `json:"projectUrl"`
	Configured bool   `json:"configured"`
}

type AdminUser struct {
	ID             string     `json:"id"`
	Email          string     `json:"email"`
	TikTokUsername string     `json:"tiktokUsername"`
	Active         bool       `json:"active"`
	Expired        bool       `json:"expired"`
	ExpiresAt      *time.Time `json:"expiresAt"`
	EmailConfirmed bool       `json:"emailConfirmed"`
	DeviceBound    bool       `json:"deviceBound"`
	DeviceBoundAt  *time.Time `json:"deviceBoundAt"`
	CreatedAt      time.Time  `json:"createdAt"`
	LastSignInAt   time.Time  `json:"lastSignInAt"`
}

type CreateAdminUserInput struct {
	Email          string `json:"email"`
	Password       string `json:"password"`
	TikTokUsername string `json:"tiktokUsername"`
	TrialDays      int    `json:"trialDays"`
}

type UpdateAdminUserInput struct {
	ID             string `json:"id"`
	Email          string `json:"email"`
	Password       string `json:"password"`
	TikTokUsername string `json:"tiktokUsername"`
	Active         bool   `json:"active"`
	TrialDays      int    `json:"trialDays"`
}
