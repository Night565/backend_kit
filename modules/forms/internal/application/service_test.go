package application

import (
	"context"
	stderrors "errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/forms/internal/application/ports"
	"github.com/Night565/backend_kit/modules/forms/internal/domain"
)

var (
	testActor = uuid.MustParse("11111111-1111-7111-8111-111111111111")
	testNow   = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
)

func TestCreateForm(t *testing.T) {
	service, _, publisher, auditor := newTestService(t)

	form, err := service.CreateForm(context.Background(), sampleFormInput())
	if err != nil {
		t.Fatalf("CreateForm() error = %v", err)
	}
	if form.Version != 1 || form.Status != domain.StatusActive {
		t.Fatalf("form = %+v", form)
	}
	if form.CreatedAt != testNow || form.UpdatedAt != testNow {
		t.Fatalf("timestamps = %v / %v", form.CreatedAt, form.UpdatedAt)
	}
	if len(publisher.events) != 0 {
		t.Fatalf("events = %d", len(publisher.events))
	}
	if len(auditor.events) != 1 || auditor.events[0].Action != ports.ActionFormCreated {
		t.Fatalf("audit events = %+v", auditor.events)
	}
}

func TestCreateFormRejectsDuplicateSlug(t *testing.T) {
	service, _, _, _ := newTestService(t)
	if _, err := service.CreateForm(context.Background(), sampleFormInput()); err != nil {
		t.Fatalf("CreateForm() error = %v", err)
	}
	_, err := service.CreateForm(context.Background(), sampleFormInput())
	if !apperrors.IsCode(err, apperrors.CodeConflict) {
		t.Fatalf("error = %v, want conflict", err)
	}
}

func TestGetPublicFormHidesDraft(t *testing.T) {
	service, _, _, _ := newTestService(t)
	input := sampleFormInput()
	input.Status = "draft"

	form, err := service.CreateForm(context.Background(), input)
	if err != nil {
		t.Fatalf("CreateForm() error = %v", err)
	}
	if _, err := service.GetPublicForm(context.Background(), "contact"); !apperrors.IsCode(err, apperrors.CodeNotFound) {
		t.Fatalf("GetPublicForm() error = %v, want not found", err)
	}

	if _, err := service.UpdateForm(context.Background(), UpdateFormInput{
		ActorID:         testActor,
		FormID:          form.ID,
		ExpectedVersion: form.Version,
		Slug:            form.Slug,
		Title:           form.Title,
		Description:     form.Description,
		Status:          "active",
		Fields:          form.Fields,
		Settings:        form.Settings,
	}); err != nil {
		t.Fatalf("UpdateForm() error = %v", err)
	}

	if _, err := service.GetPublicForm(context.Background(), "contact"); err != nil {
		t.Fatalf("GetPublicForm() error = %v", err)
	}
}

func TestSubmitPublishesEvent(t *testing.T) {
	service, _, publisher, _ := newTestService(t)
	if _, err := service.CreateForm(context.Background(), sampleFormInput()); err != nil {
		t.Fatalf("CreateForm() error = %v", err)
	}

	submission, err := service.Submit(context.Background(), SubmitInput{
		Slug:      "contact",
		Data:      map[string]any{"name": " Alice ", "email": "alice@example.com"},
		SourceURL: "https://example.com/contact",
		UserAgent: "test",
	})
	if err != nil {
		t.Fatalf("Submit() error = %v", err)
	}
	if submission.Status != domain.SubmissionStatusNew {
		t.Fatalf("status = %q", submission.Status)
	}
	if submission.Data["name"] != "Alice" {
		t.Fatalf("data = %+v", submission.Data)
	}
	if _, ok := submission.Data["message"]; ok {
		t.Fatalf("optional empty value must be omitted: %+v", submission.Data)
	}
	if len(publisher.events) != 1 {
		t.Fatalf("events = %d", len(publisher.events))
	}
	event, ok := publisher.events[0].(ports.SubmissionCreatedEvent)
	if !ok {
		t.Fatalf("event type = %T", publisher.events[0])
	}
	if event.SubmissionID != submission.ID || event.FormSlug != "contact" || event.Data["email"] != "alice@example.com" {
		t.Fatalf("event = %+v", event)
	}
}

func TestSubmitHoneypotStoresSpam(t *testing.T) {
	service, store, publisher, _ := newTestService(t)
	if _, err := service.CreateForm(context.Background(), sampleFormInput()); err != nil {
		t.Fatalf("CreateForm() error = %v", err)
	}

	submission, err := service.Submit(context.Background(), SubmitInput{
		Slug: "contact",
		Data: map[string]any{"_hp": "bot", "name": "Alice", "email": "alice@example.com"},
	})
	if err != nil {
		t.Fatalf("Submit() error = %v", err)
	}
	if submission.Status != domain.SubmissionStatusSpam {
		t.Fatalf("status = %q", submission.Status)
	}
	if len(submission.Data) != 0 {
		t.Fatalf("spam data = %+v", submission.Data)
	}
	if len(publisher.events) != 0 {
		t.Fatalf("events = %d", len(publisher.events))
	}
	if store.submissions[submission.ID].Status != domain.SubmissionStatusSpam {
		t.Fatal("spam submission is not stored")
	}
}

func TestSubmitValidation(t *testing.T) {
	service, _, _, _ := newTestService(t)
	if _, err := service.CreateForm(context.Background(), sampleFormInput()); err != nil {
		t.Fatalf("CreateForm() error = %v", err)
	}

	_, err := service.Submit(context.Background(), SubmitInput{
		Slug: "contact",
		Data: map[string]any{"name": "Alice", "email": "not-an-email"},
	})
	appErr, ok := apperrors.From(err)
	if !ok || appErr.Code != apperrors.CodeValidation {
		t.Fatalf("error = %v, want validation", err)
	}
	if len(appErr.Details) != 1 || appErr.Details[0].Field != "data.email" || appErr.Details[0].Code != "email" {
		t.Fatalf("details = %+v", appErr.Details)
	}

	_, err = service.Submit(context.Background(), SubmitInput{Slug: "missing", Data: map[string]any{}})
	if !apperrors.IsCode(err, apperrors.CodeNotFound) {
		t.Fatalf("error = %v, want not found", err)
	}
}

func TestUpdateSubmissionStatusAndDelete(t *testing.T) {
	service, _, _, auditor := newTestService(t)
	if _, err := service.CreateForm(context.Background(), sampleFormInput()); err != nil {
		t.Fatalf("CreateForm() error = %v", err)
	}
	submission, err := service.Submit(context.Background(), SubmitInput{
		Slug: "contact",
		Data: map[string]any{"name": "Alice", "email": "alice@example.com"},
	})
	if err != nil {
		t.Fatalf("Submit() error = %v", err)
	}

	updated, err := service.UpdateSubmissionStatus(context.Background(), UpdateSubmissionStatusInput{
		ActorID:         testActor,
		FormID:          submission.FormID,
		SubmissionID:    submission.ID,
		ExpectedVersion: submission.Version,
		Status:          "processed",
	})
	if err != nil {
		t.Fatalf("UpdateSubmissionStatus() error = %v", err)
	}
	if updated.Version != 2 || updated.Status != domain.SubmissionStatusProcessed {
		t.Fatalf("updated = %+v", updated)
	}
	if len(auditor.events) == 0 || auditor.events[len(auditor.events)-1].Action != ports.ActionSubmissionUpdated {
		t.Fatalf("audit events = %+v", auditor.events)
	}

	_, err = service.UpdateSubmissionStatus(context.Background(), UpdateSubmissionStatusInput{
		ActorID:         testActor,
		FormID:          submission.FormID,
		SubmissionID:    submission.ID,
		ExpectedVersion: 1,
		Status:          "read",
	})
	if !apperrors.IsCode(err, apperrors.CodePreconditionFailed) {
		t.Fatalf("error = %v, want precondition failed", err)
	}

	if err := service.DeleteSubmission(context.Background(), DeleteSubmissionInput{
		ActorID:         testActor,
		FormID:          submission.FormID,
		SubmissionID:    submission.ID,
		ExpectedVersion: updated.Version,
	}); err != nil {
		t.Fatalf("DeleteSubmission() error = %v", err)
	}
	if _, err := service.GetSubmission(context.Background(), submission.FormID, submission.ID); !apperrors.IsCode(err, apperrors.CodeNotFound) {
		t.Fatalf("GetSubmission() error = %v, want not found", err)
	}
}

func TestListSubmissionsPagination(t *testing.T) {
	service, _, _, _ := newTestService(t)
	form, err := service.CreateForm(context.Background(), sampleFormInput())
	if err != nil {
		t.Fatalf("CreateForm() error = %v", err)
	}

	for index := 0; index < 3; index++ {
		_, err := service.Submit(context.Background(), SubmitInput{
			Slug: "contact",
			Data: map[string]any{"name": "Alice", "email": "alice@example.com"},
		})
		if err != nil {
			t.Fatalf("Submit() error = %v", err)
		}
	}

	first, err := service.ListSubmissions(context.Background(), ListSubmissionsInput{FormID: form.ID, Limit: 2})
	if err != nil {
		t.Fatalf("ListSubmissions() error = %v", err)
	}
	if len(first.Submissions) != 2 || first.NextCursor == "" {
		t.Fatalf("first page = %d, cursor = %q", len(first.Submissions), first.NextCursor)
	}

	second, err := service.ListSubmissions(context.Background(), ListSubmissionsInput{
		FormID: form.ID,
		Limit:  2,
		Cursor: first.NextCursor,
	})
	if err != nil {
		t.Fatalf("ListSubmissions() error = %v", err)
	}
	if len(second.Submissions) != 1 || second.NextCursor != "" {
		t.Fatalf("second page = %d, cursor = %q", len(second.Submissions), second.NextCursor)
	}
}

func TestCleanup(t *testing.T) {
	service, store, _, _ := newTestService(t)
	form, err := service.CreateForm(context.Background(), sampleFormInput())
	if err != nil {
		t.Fatalf("CreateForm() error = %v", err)
	}

	old := testNow.Add(-100 * 24 * time.Hour)
	addSubmission := func(status domain.SubmissionStatus, created time.Time, deleted bool) {
		id := uuid.New()
		var deletedAt *time.Time
		if deleted {
			value := created.Add(time.Hour)
			deletedAt = &value
		}
		store.submissions[id] = domain.Submission{
			ID:        id,
			FormID:    form.ID,
			Status:    status,
			Version:   1,
			CreatedAt: created,
			UpdatedAt: created,
			DeletedAt: deletedAt,
		}
	}
	addSubmission(domain.SubmissionStatusSpam, old, false)
	addSubmission(domain.SubmissionStatusRead, old, true)
	addSubmission(domain.SubmissionStatusNew, old, false)

	cleaner, err := NewCleaner(CleanupConfig{
		Store:            store,
		Clock:            clock.NewFake(testNow),
		Logger:           logger.Nop(),
		SpamRetention:    30 * 24 * time.Hour,
		DeletedRetention: 7 * 24 * time.Hour,
	})
	if err != nil {
		t.Fatalf("NewCleaner() error = %v", err)
	}
	result, err := cleaner.Run(context.Background(), CleanupOptions{Batch: 10})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.Spam != 1 || result.Deleted != 1 || result.Submissions != 0 {
		t.Fatalf("result = %+v", result)
	}
}

func TestValidationErrorMapping(t *testing.T) {
	err := validationError(&domain.FieldError{Field: "title", Code: "required"})
	var appErr *apperrors.Error
	if !stderrors.As(err, &appErr) || appErr.Code != apperrors.CodeValidation {
		t.Fatalf("error = %v", err)
	}
}

func newTestService(t *testing.T) (*Service, *fakeStore, *fakePublisher, *fakeAuditor) {
	t.Helper()
	store := newFakeStore()
	publisher := &fakePublisher{}
	auditor := &fakeAuditor{}
	service, err := New(Config{
		Store:     store,
		Clock:     clock.NewFake(testNow),
		Logger:    logger.Nop(),
		Auditor:   auditor,
		Publisher: publisher,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return service, store, publisher, auditor
}

func sampleFormInput() CreateFormInput {
	return CreateFormInput{
		ActorID: testActor,
		Slug:    "contact",
		Title:   "Contact",
		Status:  "active",
		Fields: []domain.Field{
			{Key: "name", Type: domain.FieldTypeText, Label: "Name", Required: true},
			{Key: "email", Type: domain.FieldTypeEmail, Label: "Email", Required: true},
			{Key: "message", Type: domain.FieldTypeTextarea, Label: "Message", MaxLength: 500},
		},
		Settings: domain.Settings{
			SuccessMessage: "Thanks",
			HoneypotField:  "_hp",
		},
	}
}
