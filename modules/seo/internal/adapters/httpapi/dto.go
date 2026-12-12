package httpapi

import (
	"time"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/seo/internal/domain"
)

type redirectRequest struct {
	FromPath   string `json:"from_path" validate:"required,max=2048"`
	ToPath     string `json:"to_path" validate:"required,max=2048"`
	MatchType  string `json:"match_type"`
	StatusCode int    `json:"status_code"`
	Enabled    *bool  `json:"enabled"`
}

type redirectResponse struct {
	ID         string    `json:"id"`
	FromPath   string    `json:"from_path"`
	ToPath     string    `json:"to_path"`
	MatchType  string    `json:"match_type"`
	StatusCode int       `json:"status_code"`
	Enabled    bool      `json:"enabled"`
	Version    int64     `json:"version"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type listRedirectsResponse struct {
	Redirects []redirectResponse `json:"redirects"`
}

type resolveResponse struct {
	Redirect *resolvedRedirectResponse `json:"redirect"`
}

type resolvedRedirectResponse struct {
	Location   string `json:"location"`
	StatusCode int    `json:"status_code"`
}

func redirectDraftFromRequest(request redirectRequest) (domain.RedirectDraft, error) {
	matchType, err := domain.ParseMatchType(request.MatchType)
	if err != nil {
		return domain.RedirectDraft{}, apperrors.Validation(apperrors.Detail{Field: "match_type", Code: "oneof"})
	}
	enabled := true
	if request.Enabled != nil {
		enabled = *request.Enabled
	}
	return domain.RedirectDraft{
		FromPath:   request.FromPath,
		ToPath:     request.ToPath,
		MatchType:  matchType,
		StatusCode: request.StatusCode,
		Enabled:    enabled,
	}, nil
}

func redirectToResponse(redirect domain.Redirect) redirectResponse {
	return redirectResponse{
		ID:         redirect.ID.String(),
		FromPath:   redirect.FromPath,
		ToPath:     redirect.ToPath,
		MatchType:  redirect.MatchType.String(),
		StatusCode: redirect.StatusCode,
		Enabled:    redirect.Enabled,
		Version:    redirect.Version,
		CreatedAt:  redirect.CreatedAt,
		UpdatedAt:  redirect.UpdatedAt,
	}
}
