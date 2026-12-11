package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/forms/internal/application"
	"github.com/Night565/backend_kit/modules/forms/internal/domain"
)

var (
	testUser       = uuid.MustParse("11111111-1111-7111-8111-111111111111")
	testFormID     = uuid.MustParse("22222222-2222-7222-8222-222222222222")
	testSubmission = uuid.MustParse("33333333-3333-7333-8333-333333333333")
	testTime       = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	testIdentity   = auth.Identity{UserID: testUser, SessionID: uuid.MustParse("44444444-4444-7444-8444-444444444444"), Role: auth.RoleAdmin}
)

type fakeService struct {
	createForm             func(context.Context, application.CreateFormInput) (domain.Form, error)
	updateForm             func(context.Context, application.UpdateFormInput) (domain.Form, error)
	archiveForm            func(context.Context, application.ArchiveFormInput) error
	listForms              func(context.Context, application.ListFormsInput) (application.ListFormsResult, error)
	getForm                func(context.Context, uuid.UUID) (domain.Form, error)
	getPublicForm          func(context.Context, string) (domain.Form, error)
	submit                 func(context.Context, application.SubmitInput) (domain.Submission, error)
	listSubmissions        func(context.Context, application.ListSubmissionsInput) (application.ListSubmissionsResult, error)
	getSubmission          func(context.Context, uuid.UUID, uuid.UUID) (domain.Submission, error)
	updateSubmissionStatus func(context.Context, application.UpdateSubmissionStatusInput) (domain.Submission, error)
	deleteSubmission       func(context.Context, application.DeleteSubmissionInput) error
	submitInput            *application.SubmitInput
	listSubmissionsInput   *application.ListSubmissionsInput
}

func (s *fakeService) CreateForm(ctx context.Context, in application.CreateFormInput) (domain.Form, error) {
	if s.createForm != nil {
		return s.createForm(ctx, in)
	}
	return domain.Form{}, apperrors.NotFound("")
}

func (s *fakeService) UpdateForm(ctx context.Context, in application.UpdateFormInput) (domain.Form, error) {
	if s.updateForm != nil {
		return s.updateForm(ctx, in)
	}
	return domain.Form{}, apperrors.NotFound("")
}

func (s *fakeService) ArchiveForm(ctx context.Context, in application.ArchiveFormInput) error {
	if s.archiveForm != nil {
		return s.archiveForm(ctx, in)
	}
	return apperrors.NotFound("")
}

func (s *fakeService) ListForms(ctx context.Context, in application.ListFormsInput) (application.ListFormsResult, error) {
	if s.listForms != nil {
		return s.listForms(ctx, in)
	}
	return application.ListFormsResult{}, nil
}

func (s *fakeService) GetForm(ctx context.Context, id uuid.UUID) (domain.Form, error) {
	if s.getForm != nil {
		return s.getForm(ctx, id)
	}
	return domain.Form{}, apperrors.NotFound("")
}

func (s *fakeService) GetPublicForm(ctx context.Context, slug string) (domain.Form, error) {
	if s.getPublicForm != nil {
		return s.getPublicForm(ctx, slug)
	}
	return domain.Form{}, apperrors.NotFound("")
}

func (s *fakeService) Submit(ctx context.Context, in application.SubmitInput) (domain.Submission, error) {
	s.submitInput = &in
	if s.submit != nil {
		return s.submit(ctx, in)
	}
	return domain.Submission{}, apperrors.NotFound("")
}

func (s *fakeService) ListSubmissions(ctx context.Context, in application.ListSubmissionsInput) (application.ListSubmissionsResult, error) {
	s.listSubmissionsInput = &in
	if s.listSubmissions != nil {
		return s.listSubmissions(ctx, in)
	}
	return application.ListSubmissionsResult{}, nil
}

func (s *fakeService) GetSubmission(ctx context.Context, formID, submissionID uuid.UUID) (domain.Submission, error) {
	if s.getSubmission != nil {
		return s.getSubmission(ctx, formID, submissionID)
	}
	return domain.Submission{}, apperrors.NotFound("")
}

func (s *fakeService) UpdateSubmissionStatus(ctx context.Context, in application.UpdateSubmissionStatusInput) (domain.Submission, error) {
	if s.updateSubmissionStatus != nil {
		return s.updateSubmissionStatus(ctx, in)
	}
	return domain.Submission{}, apperrors.NotFound("")
}

func (s *fakeService) DeleteSubmission(ctx context.Context, in application.DeleteSubmissionInput) error {
	if s.deleteSubmission != nil {
		return s.deleteSubmission(ctx, in)
	}
	return apperrors.NotFound("")
}

type fakeAccess struct {
	allow bool
	err   error
}

func (a *fakeAccess) Can(context.Context, auth.Identity, string) (bool, error) {
	return a.allow, a.err
}

func (a *fakeAccess) Require(string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if a.err != nil {
				httpx.WriteError(w, r, apperrors.Internal(a.err))
				return
			}
			if !a.allow {
				httpx.WriteError(w, r, apperrors.Forbidden("Access denied"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func TestCreateForm(t *testing.T) {
	service := &fakeService{
		createForm: func(_ context.Context, in application.CreateFormInput) (domain.Form, error) {
			return sampleForm(), nil
		},
	}
	handler := newTestHandler(t, service, &fakeAccess{allow: true}, true, true)

	body := `{"slug":"contact","title":"Contact","status":"active","fields":[{"key":"email","type":"email","label":"Email","required":true}]}`
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if recorder.Header().Get("ETag") != `"1"` {
		t.Fatalf("etag = %q", recorder.Header().Get("ETag"))
	}
	var response struct {
		Data formResponse `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Data.Slug != "contact" || response.Data.ID != testFormID.String() {
		t.Fatalf("response = %+v", response.Data)
	}
}

func TestCreateFormRequiresAuthentication(t *testing.T) {
	handler := newTestHandler(t, &fakeService{}, &fakeAccess{allow: true}, true, false)
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestPublicRoutesSkipCSRF(t *testing.T) {
	service := &fakeService{
		getPublicForm: func(context.Context, string) (domain.Form, error) {
			return sampleForm(), nil
		},
		submit: func(context.Context, application.SubmitInput) (domain.Submission, error) {
			return sampleSubmission(), nil
		},
	}
	handler := newTestHandler(t, service, &fakeAccess{allow: true}, false, true)

	public := httptest.NewRequest(http.MethodPost, "/public/contact/submissions",
		strings.NewReader(`{"data":{"email":"alice@example.com"}}`))
	public.Header.Set("Content-Type", "application/json")
	publicRecorder := httptest.NewRecorder()
	handler.ServeHTTP(publicRecorder, public)
	if publicRecorder.Code != http.StatusCreated {
		t.Fatalf("public status = %d, body = %s", publicRecorder.Code, publicRecorder.Body.String())
	}
	if service.submitInput == nil || service.submitInput.Slug != "contact" {
		t.Fatalf("submit input = %+v", service.submitInput)
	}

	admin := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{}`))
	admin.Header.Set("Content-Type", "application/json")
	adminRecorder := httptest.NewRecorder()
	handler.ServeHTTP(adminRecorder, admin)
	if adminRecorder.Code != http.StatusForbidden {
		t.Fatalf("admin status = %d, want 403", adminRecorder.Code)
	}
}

func TestGetFormETag(t *testing.T) {
	service := &fakeService{
		getForm: func(context.Context, uuid.UUID) (domain.Form, error) {
			return sampleForm(), nil
		},
	}
	handler := newTestHandler(t, service, &fakeAccess{allow: true}, true, true)

	request := httptest.NewRequest(http.MethodGet, "/"+testFormID.String(), nil)
	request.Header.Set("If-None-Match", `"1"`)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNotModified {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestUpdateFormRequiresIfMatch(t *testing.T) {
	handler := newTestHandler(t, &fakeService{}, &fakeAccess{allow: true}, true, true)
	request := httptest.NewRequest(http.MethodPut, "/"+testFormID.String(), strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusPreconditionFailed {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestListSubmissionsPassesFilters(t *testing.T) {
	service := &fakeService{
		listSubmissions: func(context.Context, application.ListSubmissionsInput) (application.ListSubmissionsResult, error) {
			return application.ListSubmissionsResult{Submissions: []domain.Submission{sampleSubmission()}}, nil
		},
	}
	handler := newTestHandler(t, service, &fakeAccess{allow: true}, true, true)

	request := httptest.NewRequest(http.MethodGet,
		"/"+testFormID.String()+"/submissions?status=new&from=2026-12-01&to=2026-12-31&limit=10", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if service.listSubmissionsInput == nil {
		t.Fatal("list input was not captured")
	}
	input := service.listSubmissionsInput
	if input.Status != "new" || input.Limit != 10 || input.From == nil || input.To == nil {
		t.Fatalf("list input = %+v", input)
	}
}

func TestSubmitValidationError(t *testing.T) {
	service := &fakeService{
		submit: func(context.Context, application.SubmitInput) (domain.Submission, error) {
			return domain.Submission{}, apperrors.Validation(apperrors.Detail{Field: "data.email", Code: "email"})
		},
	}
	handler := newTestHandler(t, service, &fakeAccess{allow: true}, true, true)

	request := httptest.NewRequest(http.MethodPost, "/public/contact/submissions",
		strings.NewReader(`{"data":{"email":"bad"}}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"field":"data.email"`) {
		t.Fatalf("body = %s", recorder.Body.String())
	}
}

func TestSubmitRateLimit(t *testing.T) {
	service := &fakeService{
		submit: func(context.Context, application.SubmitInput) (domain.Submission, error) {
			return sampleSubmission(), nil
		},
	}
	handler, err := New(Config{
		Service:            service,
		Access:             &fakeAccess{allow: true},
		Identity:           identityFunc(true),
		CSRF:               CSRFConfig{Disable: true},
		RateLimit:          RateLimitConfig{Submit: RateLimitRule{PerMinute: 1, Burst: 1}},
		MaxBodyBytes:       1024,
		PublicMaxBodyBytes: 512,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	send := func() int {
		request := httptest.NewRequest(http.MethodPost, "/public/contact/submissions",
			strings.NewReader(`{"data":{"email":"alice@example.com"}}`))
		request.Header.Set("Content-Type", "application/json")
		request.RemoteAddr = "203.0.113.10:1234"
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder.Code
	}
	if code := send(); code != http.StatusCreated {
		t.Fatalf("first status = %d", code)
	}
	if code := send(); code != http.StatusTooManyRequests {
		t.Fatalf("second status = %d, want 429", code)
	}
}

func newTestHandler(t *testing.T, service Service, access Authorizer, csrfDisabled, identity bool) *Handler {
	t.Helper()
	handler, err := New(Config{
		Service:            service,
		Access:             access,
		Identity:           identityFunc(identity),
		CSRF:               CSRFConfig{Disable: csrfDisabled},
		RateLimit:          RateLimitConfig{Disable: true},
		MaxBodyBytes:       1024,
		PublicMaxBodyBytes: 512,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return handler
}

func identityFunc(ok bool) IdentityFunc {
	return func(context.Context) (auth.Identity, bool) {
		if !ok {
			return auth.Identity{}, false
		}
		return testIdentity, true
	}
}

func sampleForm() domain.Form {
	return domain.Form{
		ID:        testFormID,
		Slug:      "contact",
		Title:     "Contact",
		Status:    domain.StatusActive,
		Fields:    []domain.Field{{Key: "email", Type: domain.FieldTypeEmail, Label: "Email", Required: true}},
		Version:   1,
		CreatedAt: testTime,
		UpdatedAt: testTime,
	}
}

func sampleSubmission() domain.Submission {
	return domain.Submission{
		ID:        testSubmission,
		FormID:    testFormID,
		FormSlug:  "contact",
		FormTitle: "Contact",
		Status:    domain.SubmissionStatusNew,
		Data:      map[string]any{"email": "alice@example.com"},
		Version:   1,
		CreatedAt: testTime,
		UpdatedAt: testTime,
	}
}
