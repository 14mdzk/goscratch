package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/14mdzk/goscratch/internal/module/job/dto"
	"github.com/14mdzk/goscratch/internal/module/job/usecase"
	"github.com/14mdzk/goscratch/pkg/apperr"
)

type stubJobUseCase struct {
	dispatchResp *dto.JobResponse
	dispatchErr  error
	typesResp    *dto.ListJobTypesResponse

	lastType     string
	lastMaxRetry int
}

func (s *stubJobUseCase) Dispatch(_ context.Context, jobType string, _ any, maxRetry int) (*dto.JobResponse, error) {
	s.lastType = jobType
	s.lastMaxRetry = maxRetry
	return s.dispatchResp, s.dispatchErr
}

func (s *stubJobUseCase) ListJobTypes(_ context.Context) *dto.ListJobTypesResponse {
	return s.typesResp
}

var _ usecase.UseCase = (*stubJobUseCase)(nil)

func newTestJobApp(uc usecase.UseCase) *fiber.App {
	app := fiber.New()
	h := NewHandler(uc)
	app.Post("/jobs/dispatch", h.Dispatch)
	app.Get("/jobs/types", h.ListTypes)
	return app
}

func TestHandler_Dispatch(t *testing.T) {
	t.Run("default_max_retry", func(t *testing.T) {
		uc := &stubJobUseCase{
			dispatchResp: &dto.JobResponse{
				ID:        "job-1",
				Type:      "email.send",
				Status:    "queued",
				CreatedAt: "2026-11-30T00:00:00Z",
			},
		}
		app := newTestJobApp(uc)

		req := httptest.NewRequest(http.MethodPost, "/jobs/dispatch", bytes.NewReader([]byte(`{"type":"email.send","payload":{"to":"user@example.com"}}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusCreated, resp.StatusCode)
		assert.Equal(t, "email.send", uc.lastType)
		assert.Equal(t, 3, uc.lastMaxRetry)
	})

	t.Run("explicit_max_retry", func(t *testing.T) {
		uc := &stubJobUseCase{
			dispatchResp: &dto.JobResponse{ID: "job-2", Type: "audit.cleanup", Status: "queued"},
		}
		app := newTestJobApp(uc)

		req := httptest.NewRequest(http.MethodPost, "/jobs/dispatch", bytes.NewReader([]byte(`{"type":"audit.cleanup","payload":{},"max_retry":5}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusCreated, resp.StatusCode)
		assert.Equal(t, 5, uc.lastMaxRetry)
	})

	t.Run("validation_error", func(t *testing.T) {
		app := newTestJobApp(&stubJobUseCase{})
		req := httptest.NewRequest(http.MethodPost, "/jobs/dispatch", bytes.NewReader([]byte(`{"payload":{}}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("usecase_error", func(t *testing.T) {
		uc := &stubJobUseCase{dispatchErr: apperr.BadRequestf("invalid job type: unknown")}
		app := newTestJobApp(uc)

		req := httptest.NewRequest(http.MethodPost, "/jobs/dispatch", bytes.NewReader([]byte(`{"type":"unknown","payload":{}}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})
}

func TestHandler_ListTypes(t *testing.T) {
	uc := &stubJobUseCase{
		typesResp: &dto.ListJobTypesResponse{
			Types: []dto.JobTypeInfo{
				{Type: "email.send", Description: "Send email"},
			},
		},
	}
	app := newTestJobApp(uc)

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/jobs/types", nil))
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	var parsed map[string]any
	require.NoError(t, json.Unmarshal(body, &parsed))
	assert.Equal(t, true, parsed["success"])
}
