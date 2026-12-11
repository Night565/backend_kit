package httpapi

import (
	"net/http"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/forms/internal/application"
)

func (h *Handler) listSubmissions(w http.ResponseWriter, r *http.Request) {
	formID, ok := parseID(r, "formID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Form not found"))
		return
	}

	page, err := httpx.ParsePage(r, application.DefaultListLimit, application.MaxListLimit)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	from, err := parseTimeQuery(r.URL.Query().Get("from"), "from")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	to, err := parseTimeQuery(r.URL.Query().Get("to"), "to")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	result, err := h.service.ListSubmissions(r.Context(), application.ListSubmissionsInput{
		FormID: formID,
		Status: r.URL.Query().Get("status"),
		From:   from,
		To:     to,
		Limit:  page.Limit,
		Cursor: page.Cursor,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	submissions := make([]submissionSummary, 0, len(result.Submissions))
	for _, submission := range result.Submissions {
		submissions = append(submissions, submissionToSummary(submission))
	}
	httpx.WritePage(w, r, http.StatusOK, listSubmissionsResponse{Submissions: submissions},
		httpx.NewPagination(page.Limit, result.NextCursor))
}

func (h *Handler) getSubmission(w http.ResponseWriter, r *http.Request) {
	formID, ok := parseID(r, "formID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Submission not found"))
		return
	}
	submissionID, ok := parseID(r, "submissionID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Submission not found"))
		return
	}

	submission, err := h.service.GetSubmission(r.Context(), formID, submissionID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	etag, err := etagForVersion(submission.Version)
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
	httpx.WriteJSON(w, http.StatusOK, submissionToResponse(submission))
}

func (h *Handler) updateSubmission(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	formID, ok := parseID(r, "formID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Submission not found"))
		return
	}
	submissionID, ok := parseID(r, "submissionID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Submission not found"))
		return
	}
	if r.Header.Get(httpx.IfMatchHeader) == "" {
		httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
		return
	}

	current, err := h.service.GetSubmission(r.Context(), formID, submissionID)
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

	var request updateSubmissionRequest
	if !h.decode(w, r, &request, h.maxBodyBytes) {
		return
	}

	submission, err := h.service.UpdateSubmissionStatus(r.Context(), application.UpdateSubmissionStatusInput{
		ActorID:         actor.UserID,
		FormID:          formID,
		SubmissionID:    submissionID,
		ExpectedVersion: current.Version,
		Status:          request.Status,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	newETag, err := etagForVersion(submission.Version)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	httpx.SetETag(w, newETag)
	httpx.WriteJSON(w, http.StatusOK, submissionToResponse(submission))
}

func (h *Handler) deleteSubmission(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	formID, ok := parseID(r, "formID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Submission not found"))
		return
	}
	submissionID, ok := parseID(r, "submissionID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Submission not found"))
		return
	}
	if r.Header.Get(httpx.IfMatchHeader) == "" {
		httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
		return
	}

	current, err := h.service.GetSubmission(r.Context(), formID, submissionID)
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

	if err := h.service.DeleteSubmission(r.Context(), application.DeleteSubmissionInput{
		ActorID:         actor.UserID,
		FormID:          formID,
		SubmissionID:    submissionID,
		ExpectedVersion: current.Version,
	}); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.NoContent(w)
}
