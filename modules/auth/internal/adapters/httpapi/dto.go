package httpapi

import (
	"strings"
	"time"

	"github.com/Night565/backend_kit/modules/auth/internal/application"
	"github.com/Night565/backend_kit/modules/auth/internal/domain"
)

type registerRequest struct {
	Email    string `json:"email" validate:"required,email,max=254"`
	Password string `json:"password" validate:"required,min=8,max=72"`
}

func (r *registerRequest) Normalize() {
	r.Email = strings.TrimSpace(r.Email)
}

type loginRequest struct {
	Email    string `json:"email" validate:"required,email,max=254"`
	Password string `json:"password" validate:"required"`
}

func (r *loginRequest) Normalize() {
	r.Email = strings.TrimSpace(r.Email)
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password" validate:"required"`
	NewPassword     string `json:"new_password" validate:"required,min=8,max=72"`
}

type forgotPasswordRequest struct {
	Email string `json:"email" validate:"required,email,max=254"`
}

func (r *forgotPasswordRequest) Normalize() {
	r.Email = strings.TrimSpace(r.Email)
}

type resetPasswordRequest struct {
	Token       string `json:"token" validate:"required,max=512"`
	NewPassword string `json:"new_password" validate:"required,min=8,max=72"`
}

func (r *resetPasswordRequest) Normalize() {
	r.Token = strings.TrimSpace(r.Token)
}

type messageData struct {
	Message string `json:"message"`
}

type userData struct {
	User userResponse `json:"user"`
}

type userResponse struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

type sessionsData struct {
	Sessions []sessionResponse `json:"sessions"`
}

type sessionResponse struct {
	ID         string     `json:"id"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	UserAgent  string     `json:"user_agent"`
	IP         string     `json:"ip"`
	Current    bool       `json:"current"`
}

func userToResponse(user domain.User) userResponse {
	return userResponse{
		ID:        user.ID.String(),
		Email:     user.Email.String(),
		Role:      user.Role.String(),
		CreatedAt: user.CreatedAt,
	}
}

func sessionsToResponse(sessions []application.SessionInfo) sessionsData {
	response := make([]sessionResponse, 0, len(sessions))
	for _, session := range sessions {
		response = append(response, sessionResponse{
			ID:         session.ID.String(),
			CreatedAt:  session.CreatedAt,
			LastUsedAt: session.LastUsedAt,
			UserAgent:  session.UserAgent,
			IP:         session.IP,
			Current:    session.Current,
		})
	}
	return sessionsData{Sessions: response}
}
