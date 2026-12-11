package application

import (
	"context"
	"encoding/json"
	"maps"
	"strings"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/forms/internal/application/ports"
	"github.com/Night565/backend_kit/modules/forms/internal/domain"
)

type SubmitInput struct {
	Slug      string
	Data      map[string]any
	SourceURL string
	UserAgent string
}

func (s *Service) Submit(ctx context.Context, in SubmitInput) (domain.Submission, error) {
	form, err := s.GetPublicForm(ctx, in.Slug)
	if err != nil {
		return domain.Submission{}, err
	}

	id, err := uuid.NewV7()
	if err != nil {
		return domain.Submission{}, apperrors.Internal(err)
	}
	now := s.clock.Now()

	submission := domain.Submission{
		ID:          id,
		FormID:      form.ID,
		FormSlug:    form.Slug,
		FormTitle:   form.Title,
		FormVersion: form.Version,
		Schema:      form.Fields,
		Status:      domain.SubmissionStatusNew,
		SourceURL:   domain.NormalizeSourceURL(in.SourceURL),
		UserAgent:   domain.NormalizeUserAgent(in.UserAgent),
		Version:     1,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if domain.HoneypotFilled(form, in.Data) {
		submission.Status = domain.SubmissionStatusSpam
		submission.Data = map[string]any{}
	} else {
		data, err := domain.NormalizeSubmissionData(form, in.Data)
		if err != nil {
			return domain.Submission{}, validationError(err)
		}
		encoded, err := json.Marshal(data)
		if err != nil {
			return domain.Submission{}, apperrors.Internal(err)
		}
		if len(encoded) > s.maxDataBytes {
			return domain.Submission{}, apperrors.Validation(apperrors.Detail{Field: "data", Code: "max"})
		}
		submission.Data = data
	}

	if err := s.store.Submissions().Insert(ctx, submission); err != nil {
		return domain.Submission{}, mapSubmissionStoreError(err)
	}

	if submission.Status == domain.SubmissionStatusNew && s.publisher != nil {
		event := ports.SubmissionCreatedEvent{
			SubmissionID: submission.ID,
			FormID:       submission.FormID,
			FormSlug:     submission.FormSlug,
			FormTitle:    submission.FormTitle,
			Data:         maps.Clone(submission.Data),
			CreatedAt:    submission.CreatedAt,
		}
		if err := s.publisher.Publish(ctx, event); err != nil {
			s.logger(ctx).Warn("forms: publish submission created event",
				"error", err,
				"submission_id", submission.ID.String(),
			)
		}
	}

	return submission, nil
}

type ListSubmissionsInput struct {
	FormID uuid.UUID
	Status string
	From   *time.Time
	To     *time.Time
	Limit  int
	Cursor string
}

type ListSubmissionsResult struct {
	Submissions []domain.Submission
	NextCursor  string
}

func (s *Service) ListSubmissions(ctx context.Context, in ListSubmissionsInput) (ListSubmissionsResult, error) {
	if _, err := s.store.Forms().Get(ctx, in.FormID); err != nil {
		return ListSubmissionsResult{}, mapFormStoreError(err)
	}

	limit := in.Limit
	if limit <= 0 {
		limit = DefaultListLimit
	}
	if limit > MaxListLimit {
		limit = MaxListLimit
	}

	filter := ports.SubmissionListFilter{
		FormID: in.FormID,
		From:   in.From,
		To:     in.To,
		Limit:  limit + 1,
	}
	if strings.TrimSpace(in.Status) != "" {
		status, err := domain.ParseSubmissionStatus(in.Status)
		if err != nil {
			return ListSubmissionsResult{}, validationError(err)
		}
		filter.Status = status
	}
	if in.From != nil && in.To != nil && in.From.After(*in.To) {
		return ListSubmissionsResult{}, apperrors.Validation(apperrors.Detail{Field: "from", Code: "invalid"})
	}
	if in.Cursor != "" {
		cursor, err := decodeSubmissionCursor(in.Cursor)
		if err != nil {
			return ListSubmissionsResult{}, apperrors.Validation(apperrors.Detail{Field: "cursor", Code: "invalid"})
		}
		filter.Cursor = cursor
	}

	submissions, err := s.store.Submissions().List(ctx, filter)
	if err != nil {
		return ListSubmissionsResult{}, mapSubmissionStoreError(err)
	}

	result := ListSubmissionsResult{Submissions: submissions}
	if len(submissions) > limit {
		result.Submissions = submissions[:limit]
		last := result.Submissions[len(result.Submissions)-1]
		result.NextCursor = encodeCursor(last.CreatedAt, last.ID)
	}
	return result, nil
}

func (s *Service) GetSubmission(ctx context.Context, formID, submissionID uuid.UUID) (domain.Submission, error) {
	submission, err := s.store.Submissions().Get(ctx, formID, submissionID)
	if err != nil {
		return domain.Submission{}, mapSubmissionStoreError(err)
	}
	return submission, nil
}

type UpdateSubmissionStatusInput struct {
	ActorID         uuid.UUID
	FormID          uuid.UUID
	SubmissionID    uuid.UUID
	ExpectedVersion int64
	Status          string
}

func (s *Service) UpdateSubmissionStatus(ctx context.Context, in UpdateSubmissionStatusInput) (domain.Submission, error) {
	if in.ActorID == uuid.Nil {
		return domain.Submission{}, apperrors.Unauthorized("Authentication required")
	}
	if in.ExpectedVersion <= 0 {
		return domain.Submission{}, apperrors.PreconditionFailed("If-Match header is required")
	}

	status, err := domain.ParseSubmissionStatus(in.Status)
	if err != nil {
		return domain.Submission{}, validationError(err)
	}

	submission, err := s.store.Submissions().UpdateStatus(ctx, in.FormID, in.SubmissionID, in.ExpectedVersion, status, s.clock.Now())
	if err != nil {
		return domain.Submission{}, mapSubmissionStoreError(err)
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:       ports.ActionSubmissionUpdated,
		Outcome:      ports.AuditOutcomeSuccess,
		ActorID:      in.ActorID,
		FormID:       submission.FormID,
		SubmissionID: submission.ID,
		Version:      submission.Version,
	})
	return submission, nil
}

type DeleteSubmissionInput struct {
	ActorID         uuid.UUID
	FormID          uuid.UUID
	SubmissionID    uuid.UUID
	ExpectedVersion int64
}

func (s *Service) DeleteSubmission(ctx context.Context, in DeleteSubmissionInput) error {
	if in.ActorID == uuid.Nil {
		return apperrors.Unauthorized("Authentication required")
	}
	if in.ExpectedVersion <= 0 {
		return apperrors.PreconditionFailed("If-Match header is required")
	}

	deleted, err := s.store.Submissions().SoftDelete(ctx, in.FormID, in.SubmissionID, in.ExpectedVersion, s.clock.Now())
	if err != nil {
		return mapSubmissionStoreError(err)
	}
	if !deleted {
		return apperrors.NotFound("Submission not found")
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:       ports.ActionSubmissionDeleted,
		Outcome:      ports.AuditOutcomeSuccess,
		ActorID:      in.ActorID,
		FormID:       in.FormID,
		SubmissionID: in.SubmissionID,
	})
	return nil
}
