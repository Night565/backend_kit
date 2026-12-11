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
	"github.com/Night565/backend_kit/modules/notifications/internal/application"
	"github.com/Night565/backend_kit/modules/notifications/internal/domain"
)

var (
	testUser       = uuid.MustParse("11111111-1111-7111-8111-111111111111")
	testTemplateID = uuid.MustParse("22222222-2222-7222-8222-222222222222")
	testRuleID     = uuid.MustParse("33333333-3333-7333-8333-333333333333")
	testDeliveryID = uuid.MustParse("44444444-4444-7444-8444-444444444444")
	testTime       = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	testIdentity   = auth.Identity{UserID: testUser, SessionID: uuid.MustParse("55555555-5555-7555-8555-555555555555"), Role: auth.RoleAdmin}
)

type fakeService struct {
	createTemplate  func(context.Context, application.CreateTemplateInput) (domain.Template, error)
	updateTemplate  func(context.Context, application.UpdateTemplateInput) (domain.Template, error)
	deleteTemplate  func(context.Context, application.DeleteTemplateInput) error
	getTemplate     func(context.Context, uuid.UUID) (domain.Template, error)
	listTemplates   func(context.Context, application.ListTemplatesInput) (application.ListTemplatesResult, error)
	previewTemplate func(context.Context, application.PreviewTemplateInput) (domain.Rendered, error)
	testTemplate    func(context.Context, application.TestTemplateInput) ([]uuid.UUID, error)

	createRule func(context.Context, application.CreateRuleInput) (domain.Rule, error)
	updateRule func(context.Context, application.UpdateRuleInput) (domain.Rule, error)
	deleteRule func(context.Context, application.DeleteRuleInput) error
	getRule    func(context.Context, uuid.UUID) (domain.Rule, error)
	listRules  func(context.Context, application.ListRulesInput) (application.ListRulesResult, error)

	listDeliveries func(context.Context, application.ListDeliveriesInput) (application.ListDeliveriesResult, error)
	getDelivery    func(context.Context, uuid.UUID) (domain.Delivery, error)
	retryDelivery  func(context.Context, application.RetryDeliveryInput) (domain.Delivery, error)

	ruleInput       *application.CreateRuleInput
	testInput       *application.TestTemplateInput
	deliveriesInput *application.ListDeliveriesInput
}

func (s *fakeService) CreateTemplate(ctx context.Context, in application.CreateTemplateInput) (domain.Template, error) {
	if s.createTemplate != nil {
		return s.createTemplate(ctx, in)
	}
	return domain.Template{}, apperrors.NotFound("")
}

func (s *fakeService) UpdateTemplate(ctx context.Context, in application.UpdateTemplateInput) (domain.Template, error) {
	if s.updateTemplate != nil {
		return s.updateTemplate(ctx, in)
	}
	return domain.Template{}, apperrors.NotFound("")
}

func (s *fakeService) DeleteTemplate(ctx context.Context, in application.DeleteTemplateInput) error {
	if s.deleteTemplate != nil {
		return s.deleteTemplate(ctx, in)
	}
	return apperrors.NotFound("")
}

func (s *fakeService) GetTemplate(ctx context.Context, id uuid.UUID) (domain.Template, error) {
	if s.getTemplate != nil {
		return s.getTemplate(ctx, id)
	}
	return domain.Template{}, apperrors.NotFound("")
}

func (s *fakeService) ListTemplates(ctx context.Context, in application.ListTemplatesInput) (application.ListTemplatesResult, error) {
	if s.listTemplates != nil {
		return s.listTemplates(ctx, in)
	}
	return application.ListTemplatesResult{}, nil
}

func (s *fakeService) PreviewTemplate(ctx context.Context, in application.PreviewTemplateInput) (domain.Rendered, error) {
	if s.previewTemplate != nil {
		return s.previewTemplate(ctx, in)
	}
	return domain.Rendered{}, nil
}

func (s *fakeService) TestTemplate(ctx context.Context, in application.TestTemplateInput) ([]uuid.UUID, error) {
	s.testInput = &in
	if s.testTemplate != nil {
		return s.testTemplate(ctx, in)
	}
	return nil, nil
}

func (s *fakeService) CreateRule(ctx context.Context, in application.CreateRuleInput) (domain.Rule, error) {
	s.ruleInput = &in
	if s.createRule != nil {
		return s.createRule(ctx, in)
	}
	return domain.Rule{}, apperrors.NotFound("")
}

func (s *fakeService) UpdateRule(ctx context.Context, in application.UpdateRuleInput) (domain.Rule, error) {
	if s.updateRule != nil {
		return s.updateRule(ctx, in)
	}
	return domain.Rule{}, apperrors.NotFound("")
}

func (s *fakeService) DeleteRule(ctx context.Context, in application.DeleteRuleInput) error {
	if s.deleteRule != nil {
		return s.deleteRule(ctx, in)
	}
	return apperrors.NotFound("")
}

func (s *fakeService) GetRule(ctx context.Context, id uuid.UUID) (domain.Rule, error) {
	if s.getRule != nil {
		return s.getRule(ctx, id)
	}
	return domain.Rule{}, apperrors.NotFound("")
}

func (s *fakeService) ListRules(ctx context.Context, in application.ListRulesInput) (application.ListRulesResult, error) {
	if s.listRules != nil {
		return s.listRules(ctx, in)
	}
	return application.ListRulesResult{}, nil
}

func (s *fakeService) ListDeliveries(ctx context.Context, in application.ListDeliveriesInput) (application.ListDeliveriesResult, error) {
	s.deliveriesInput = &in
	if s.listDeliveries != nil {
		return s.listDeliveries(ctx, in)
	}
	return application.ListDeliveriesResult{}, nil
}

func (s *fakeService) GetDelivery(ctx context.Context, id uuid.UUID) (domain.Delivery, error) {
	if s.getDelivery != nil {
		return s.getDelivery(ctx, id)
	}
	return domain.Delivery{}, apperrors.NotFound("")
}

func (s *fakeService) RetryDelivery(ctx context.Context, in application.RetryDeliveryInput) (domain.Delivery, error) {
	if s.retryDelivery != nil {
		return s.retryDelivery(ctx, in)
	}
	return domain.Delivery{}, apperrors.NotFound("")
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

func TestCreateTemplate(t *testing.T) {
	service := &fakeService{
		createTemplate: func(context.Context, application.CreateTemplateInput) (domain.Template, error) {
			return sampleTemplate(), nil
		},
	}
	handler := newTestHandler(t, service, true, false)

	body := `{"key":"forms.contact","name":"Contact","subject":"New","text_body":"Hello"}`
	request := httptest.NewRequest(http.MethodPost, "/templates", strings.NewReader(body))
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
		Data templateResponse `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Data.Key != "forms.contact" || response.Data.ID != testTemplateID.String() {
		t.Fatalf("response = %+v", response.Data)
	}
}

func TestGetTemplateNotModified(t *testing.T) {
	service := &fakeService{
		getTemplate: func(context.Context, uuid.UUID) (domain.Template, error) {
			return sampleTemplate(), nil
		},
	}
	handler := newTestHandler(t, service, true, false)

	request := httptest.NewRequest(http.MethodGet, "/templates/"+testTemplateID.String(), nil)
	request.Header.Set("If-None-Match", `"1"`)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNotModified {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestUpdateTemplateRequiresIfMatch(t *testing.T) {
	handler := newTestHandler(t, &fakeService{}, true, false)
	request := httptest.NewRequest(http.MethodPut, "/templates/"+testTemplateID.String(), strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusPreconditionFailed {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestCreateRulePassesRecipients(t *testing.T) {
	service := &fakeService{
		createRule: func(context.Context, application.CreateRuleInput) (domain.Rule, error) {
			return sampleRule(), nil
		},
	}
	handler := newTestHandler(t, service, true, false)

	body := `{
		"name":"Contact",
		"event_name":"forms.submission.created",
		"template_key":"forms.contact",
		"recipients":{"static":["ops@example.com"],"event_paths":["data.email"]},
		"reply_to_path":"data.email"
	}`
	request := httptest.NewRequest(http.MethodPost, "/rules", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if service.ruleInput == nil || len(service.ruleInput.Recipients.Static) != 1 {
		t.Fatalf("rule input = %+v", service.ruleInput)
	}
	if service.ruleInput.Enabled != nil {
		t.Fatalf("enabled = %v, want nil", *service.ruleInput.Enabled)
	}
}

func TestTestTemplateRejectsInvalidAddress(t *testing.T) {
	handler := newTestHandler(t, &fakeService{}, true, false)
	request := httptest.NewRequest(http.MethodPost, "/templates/"+testTemplateID.String()+"/test",
		strings.NewReader(`{"to":["not-an-email"]}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestListDeliveriesPassesFilters(t *testing.T) {
	service := &fakeService{
		listDeliveries: func(context.Context, application.ListDeliveriesInput) (application.ListDeliveriesResult, error) {
			return application.ListDeliveriesResult{Deliveries: []domain.Delivery{sampleDelivery()}}, nil
		},
	}
	handler := newTestHandler(t, service, true, false)

	request := httptest.NewRequest(http.MethodGet,
		"/deliveries?status=failed&event=forms.submission.created&rule_id="+testRuleID.String()+"&from=2026-12-01&limit=10", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	input := service.deliveriesInput
	if input == nil || input.Status != "failed" || input.EventName != "forms.submission.created" {
		t.Fatalf("input = %+v", input)
	}
	if input.RuleID == nil || *input.RuleID != testRuleID {
		t.Fatalf("rule id = %+v", input.RuleID)
	}
	if input.From == nil || !input.From.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("from = %+v", input.From)
	}
}

func TestRequiresAuthentication(t *testing.T) {
	handler := newTestHandler(t, &fakeService{}, true, true)
	request := httptest.NewRequest(http.MethodPost, "/templates", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestAccessDenied(t *testing.T) {
	handler := newTestHandlerWithAccess(t, &fakeService{}, &fakeAccess{allow: false}, true, false)
	request := httptest.NewRequest(http.MethodGet, "/templates", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestCSRFRequired(t *testing.T) {
	handler := newTestHandler(t, &fakeService{}, true, false, true)
	request := httptest.NewRequest(http.MethodPost, "/templates", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func newTestHandler(t *testing.T, service Service, authenticated bool, noIdentity bool, csrf ...bool) *Handler {
	t.Helper()
	disableCSRF := true
	if len(csrf) > 0 {
		disableCSRF = !csrf[0]
	}
	return newTestHandlerWithAccess(t, service, &fakeAccess{allow: true}, authenticated, noIdentity, disableCSRF)
}

func newTestHandlerWithAccess(t *testing.T, service Service, access Authorizer, authenticated bool, noIdentity bool, csrfDisabled ...bool) *Handler {
	t.Helper()
	identity := func(context.Context) (auth.Identity, bool) {
		if noIdentity {
			return auth.Identity{}, false
		}
		return testIdentity, authenticated
	}
	disable := true
	if len(csrfDisabled) > 0 {
		disable = csrfDisabled[0]
	}
	handler, err := New(Config{
		Service:      service,
		Access:       access,
		Identity:     identity,
		CSRF:         CSRFConfig{Disable: disable},
		MaxBodyBytes: 1 << 20,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return handler
}

func sampleTemplate() domain.Template {
	return domain.Template{
		ID:        testTemplateID,
		Key:       "forms.contact",
		Name:      "Contact",
		Subject:   "New",
		TextBody:  "Hello",
		Version:   1,
		CreatedAt: testTime,
		UpdatedAt: testTime,
	}
}

func sampleRule() domain.Rule {
	ruleID := testRuleID
	return domain.Rule{
		ID:          ruleID,
		Name:        "Contact",
		EventName:   "forms.submission.created",
		TemplateKey: "forms.contact",
		Enabled:     true,
		Recipients: domain.Recipients{
			Static:     []string{"ops@example.com"},
			EventPaths: []string{"data.email"},
		},
		ReplyToPath: "data.email",
		Version:     1,
		CreatedAt:   testTime,
		UpdatedAt:   testTime,
	}
}

func sampleDelivery() domain.Delivery {
	ruleID := testRuleID
	finished := testTime
	return domain.Delivery{
		ID:              testDeliveryID,
		RuleID:          &ruleID,
		RuleName:        "Contact",
		EventName:       "forms.submission.created",
		TemplateKey:     "forms.contact",
		TemplateVersion: 1,
		Recipient:       "ops@example.com",
		Subject:         "New",
		BodyText:        "Hello",
		Status:          domain.DeliveryFailed,
		Attempts:        3,
		MaxAttempts:     3,
		NextAttemptAt:   testTime,
		LastError:       "smtp unavailable",
		CreatedAt:       testTime,
		UpdatedAt:       testTime,
		FinishedAt:      &finished,
	}
}
