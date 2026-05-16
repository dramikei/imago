// Package dto holds request/response shapes for the HTTP layer.
// All structs use go-playground/validator tags for input validation.
package dto

import "time"

type SignupRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required,min=8,max=128"`
}

type SigninRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required,min=1,max=128"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

type LogoutRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	TokenType    string `json:"token_type"`
}

type UserResponse struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

type MeResponse struct {
	User          UserResponse `json:"user"`
	QuotaUsed     int          `json:"quota_used"`
	QuotaLimit    int          `json:"quota_limit"`
	ParallelLimit int          `json:"parallel_limit"`
}

type ChangeRoleRequest struct {
	Role string `json:"role" validate:"required,oneof=free paid admin"`
}

type WSTicketRequest struct {
	JobID string `json:"job_id" validate:"required,uuid"`
}

type WSTicketResponse struct {
	Ticket    string `json:"ticket"`
	ExpiresIn int    `json:"expires_in"`
}

type ConvertResponse struct {
	JobID        string `json:"job_id"`
	Status       string `json:"status"`
	SourceFormat string `json:"source_format"`
	TargetFormat string `json:"target_format"`
}

type JobResponse struct {
	ID           string     `json:"id"`
	UserID       string     `json:"user_id"`
	Status       string     `json:"status"`
	SourceFormat string     `json:"source_format"`
	TargetFormat string     `json:"target_format"`
	Error        string     `json:"error,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	CompletedAt  *time.Time `json:"completed_at,omitempty"`
}
