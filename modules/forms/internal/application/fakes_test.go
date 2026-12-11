package application

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/modules/forms/internal/application/ports"
	"github.com/Night565/backend_kit/modules/forms/internal/domain"
)

type fakeStore struct {
	forms       map[uuid.UUID]domain.Form
	slugs       map[string]uuid.UUID
	submissions map[uuid.UUID]domain.Submission
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		forms:       make(map[uuid.UUID]domain.Form),
		slugs:       make(map[string]uuid.UUID),
		submissions: make(map[uuid.UUID]domain.Submission),
	}
}

func (s *fakeStore) Forms() ports.FormRepository {
	return fakeForms{store: s}
}

func (s *fakeStore) Submissions() ports.SubmissionRepository {
	return fakeSubmissions{store: s}
}

type fakeForms struct {
	store *fakeStore
}

func (r fakeForms) Insert(_ context.Context, form domain.Form) error {
	if _, exists := r.store.slugs[form.Slug]; exists {
		return ports.ErrSlugTaken
	}
	r.store.forms[form.ID] = form
	r.store.slugs[form.Slug] = form.ID
	return nil
}

func (r fakeForms) Get(_ context.Context, id uuid.UUID) (domain.Form, error) {
	form, ok := r.store.forms[id]
	if !ok {
		return domain.Form{}, ports.ErrNotFound
	}
	return form, nil
}

func (r fakeForms) GetBySlug(_ context.Context, slug string) (domain.Form, error) {
	id, ok := r.store.slugs[slug]
	if !ok {
		return domain.Form{}, ports.ErrNotFound
	}
	return r.store.forms[id], nil
}

func (r fakeForms) List(_ context.Context, filter ports.FormListFilter) ([]domain.Form, error) {
	forms := make([]domain.Form, 0, len(r.store.forms))
	for _, form := range r.store.forms {
		if !filter.Cursor.UpdatedAt.IsZero() {
			if form.UpdatedAt.After(filter.Cursor.UpdatedAt) ||
				(form.UpdatedAt.Equal(filter.Cursor.UpdatedAt) && form.ID.String() >= filter.Cursor.ID.String()) {
				continue
			}
		}
		forms = append(forms, form)
	}
	sort.Slice(forms, func(i, j int) bool {
		if forms[i].UpdatedAt.Equal(forms[j].UpdatedAt) {
			return forms[i].ID.String() > forms[j].ID.String()
		}
		return forms[i].UpdatedAt.After(forms[j].UpdatedAt)
	})
	if len(forms) > filter.Limit {
		forms = forms[:filter.Limit]
	}
	return forms, nil
}

func (r fakeForms) Update(_ context.Context, form domain.Form, expectedVersion int64) (domain.Form, error) {
	current, ok := r.store.forms[form.ID]
	if !ok {
		return domain.Form{}, ports.ErrNotFound
	}
	if current.Version != expectedVersion {
		return domain.Form{}, ports.ErrConflict
	}
	if existing, exists := r.store.slugs[form.Slug]; exists && existing != form.ID {
		return domain.Form{}, ports.ErrSlugTaken
	}
	delete(r.store.slugs, current.Slug)
	form.Version = current.Version + 1
	form.CreatedAt = current.CreatedAt
	r.store.forms[form.ID] = form
	r.store.slugs[form.Slug] = form.ID
	return form, nil
}

func (r fakeForms) Archive(_ context.Context, id uuid.UUID, expectedVersion int64, at time.Time) (domain.Form, error) {
	current, ok := r.store.forms[id]
	if !ok {
		return domain.Form{}, ports.ErrNotFound
	}
	if current.Version != expectedVersion {
		return domain.Form{}, ports.ErrConflict
	}
	current.Status = domain.StatusArchived
	current.Version++
	current.UpdatedAt = at
	r.store.forms[id] = current
	return current, nil
}

type fakeSubmissions struct {
	store *fakeStore
}

func (r fakeSubmissions) Insert(_ context.Context, submission domain.Submission) error {
	if _, exists := r.store.forms[submission.FormID]; !exists {
		return ports.ErrNotFound
	}
	r.store.submissions[submission.ID] = submission
	return nil
}

func (r fakeSubmissions) Get(_ context.Context, formID, submissionID uuid.UUID) (domain.Submission, error) {
	submission, ok := r.store.submissions[submissionID]
	if !ok || submission.FormID != formID || submission.DeletedAt != nil {
		return domain.Submission{}, ports.ErrNotFound
	}
	return submission, nil
}

func (r fakeSubmissions) List(_ context.Context, filter ports.SubmissionListFilter) ([]domain.Submission, error) {
	result := make([]domain.Submission, 0, len(r.store.submissions))
	for _, submission := range r.store.submissions {
		if submission.FormID != filter.FormID || submission.DeletedAt != nil {
			continue
		}
		if filter.Status != "" && submission.Status != filter.Status {
			continue
		}
		if filter.From != nil && submission.CreatedAt.Before(*filter.From) {
			continue
		}
		if filter.To != nil && !submission.CreatedAt.Before(*filter.To) {
			continue
		}
		if !filter.Cursor.CreatedAt.IsZero() {
			if submission.CreatedAt.After(filter.Cursor.CreatedAt) ||
				(submission.CreatedAt.Equal(filter.Cursor.CreatedAt) && submission.ID.String() >= filter.Cursor.ID.String()) {
				continue
			}
		}
		result = append(result, submission)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].CreatedAt.Equal(result[j].CreatedAt) {
			return result[i].ID.String() > result[j].ID.String()
		}
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})
	if len(result) > filter.Limit {
		result = result[:filter.Limit]
	}
	return result, nil
}

func (r fakeSubmissions) UpdateStatus(_ context.Context, formID, submissionID uuid.UUID, expectedVersion int64, status domain.SubmissionStatus, at time.Time) (domain.Submission, error) {
	submission, ok := r.store.submissions[submissionID]
	if !ok || submission.FormID != formID || submission.DeletedAt != nil {
		return domain.Submission{}, ports.ErrNotFound
	}
	if submission.Version != expectedVersion {
		return domain.Submission{}, ports.ErrConflict
	}
	submission.Status = status
	submission.Version++
	submission.UpdatedAt = at
	r.store.submissions[submissionID] = submission
	return submission, nil
}

func (r fakeSubmissions) SoftDelete(_ context.Context, formID, submissionID uuid.UUID, expectedVersion int64, at time.Time) (bool, error) {
	submission, ok := r.store.submissions[submissionID]
	if !ok || submission.FormID != formID || submission.DeletedAt != nil {
		return false, nil
	}
	if submission.Version != expectedVersion {
		return false, ports.ErrConflict
	}
	submission.DeletedAt = &at
	submission.UpdatedAt = at
	submission.Version++
	r.store.submissions[submissionID] = submission
	return true, nil
}

func (r fakeSubmissions) Purge(_ context.Context, filter ports.PurgeFilter) (int, error) {
	matches := make([]domain.Submission, 0, len(r.store.submissions))
	for _, submission := range r.store.submissions {
		if !filter.OlderThan.IsZero() && !submission.CreatedAt.Before(filter.OlderThan) {
			continue
		}
		if filter.Status != "" && submission.Status != filter.Status {
			continue
		}
		if filter.DeletedOnly && submission.DeletedAt == nil {
			continue
		}
		matches = append(matches, submission)
	}
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].CreatedAt.Equal(matches[j].CreatedAt) {
			return matches[i].ID.String() < matches[j].ID.String()
		}
		return matches[i].CreatedAt.Before(matches[j].CreatedAt)
	})
	if filter.Limit > 0 && len(matches) > filter.Limit {
		matches = matches[:filter.Limit]
	}
	for _, submission := range matches {
		delete(r.store.submissions, submission.ID)
	}
	return len(matches), nil
}

type fakePublisher struct {
	events []events.Event
	err    error
}

func (p *fakePublisher) Publish(_ context.Context, event events.Event) error {
	p.events = append(p.events, event)
	return p.err
}

type fakeAuditor struct {
	events []ports.AuditEvent
}

func (a *fakeAuditor) Record(_ context.Context, event ports.AuditEvent) {
	a.events = append(a.events, event)
}
