package httpapi

import (
	"net/http"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/notifications/internal/application"
)

func (h *Handler) listRules(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r, application.DefaultListLimit, application.MaxListLimit)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	input := application.ListRulesInput{
		Limit:     page.Limit,
		Cursor:    page.Cursor,
		EventName: r.URL.Query().Get("event"),
	}
	if raw := r.URL.Query().Get("enabled"); raw != "" {
		switch raw {
		case "true":
			value := true
			input.Enabled = &value
		case "false":
			value := false
			input.Enabled = &value
		default:
			httpx.WriteError(w, r, apperrors.Validation(apperrors.Detail{Field: "enabled", Code: "boolean"}))
			return
		}
	}

	result, err := h.service.ListRules(r.Context(), input)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	rules := make([]ruleResponse, 0, len(result.Rules))
	for _, rule := range result.Rules {
		rules = append(rules, ruleToResponse(rule))
	}
	httpx.WritePage(w, r, http.StatusOK, listRulesResponse{Rules: rules},
		httpx.NewPagination(page.Limit, result.NextCursor))
}

func (h *Handler) createRule(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}

	var request ruleRequest
	if !h.decode(w, r, &request) {
		return
	}

	rule, err := h.service.CreateRule(r.Context(), application.CreateRuleInput{
		ActorID:     actor.UserID,
		Name:        request.Name,
		EventName:   request.EventName,
		TemplateKey: request.TemplateKey,
		Enabled:     request.Enabled,
		Recipients:  recipientsFromRequest(request.Recipients),
		ReplyToPath: request.ReplyToPath,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	etag, err := etagForVersion(rule.Version)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	httpx.SetETag(w, etag)
	httpx.WriteJSON(w, http.StatusCreated, ruleToResponse(rule))
}

func (h *Handler) getRule(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "ruleID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Rule not found"))
		return
	}

	rule, err := h.service.GetRule(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	etag, err := etagForVersion(rule.Version)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	httpx.SetETag(w, etag)
	notModified, err := httpx.CheckIfNoneMatch(r, etag)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if notModified {
		httpx.NotModified(w)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ruleToResponse(rule))
}

func (h *Handler) updateRule(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	id, ok := parseID(r, "ruleID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Rule not found"))
		return
	}
	if r.Header.Get(httpx.IfMatchHeader) == "" {
		httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
		return
	}

	current, err := h.service.GetRule(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	etag, err := etagForVersion(current.Version)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	if err := httpx.CheckIfMatch(r, etag); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	var request ruleRequest
	if !h.decode(w, r, &request) {
		return
	}
	enabled := current.Enabled
	if request.Enabled != nil {
		enabled = *request.Enabled
	}

	rule, err := h.service.UpdateRule(r.Context(), application.UpdateRuleInput{
		ActorID:         actor.UserID,
		RuleID:          id,
		ExpectedVersion: current.Version,
		Name:            request.Name,
		EventName:       request.EventName,
		TemplateKey:     request.TemplateKey,
		Enabled:         enabled,
		Recipients:      recipientsFromRequest(request.Recipients),
		ReplyToPath:     request.ReplyToPath,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	newETag, err := etagForVersion(rule.Version)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	httpx.SetETag(w, newETag)
	httpx.WriteJSON(w, http.StatusOK, ruleToResponse(rule))
}

func (h *Handler) deleteRule(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	id, ok := parseID(r, "ruleID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Rule not found"))
		return
	}
	if r.Header.Get(httpx.IfMatchHeader) == "" {
		httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
		return
	}

	current, err := h.service.GetRule(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	etag, err := etagForVersion(current.Version)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	if err := httpx.CheckIfMatch(r, etag); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	if err := h.service.DeleteRule(r.Context(), application.DeleteRuleInput{
		ActorID:         actor.UserID,
		RuleID:          id,
		ExpectedVersion: current.Version,
	}); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.NoContent(w)
}
