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

	"github.com/14mdzk/goscratch/internal/module/auth/dto"
	"github.com/14mdzk/goscratch/internal/module/auth/usecase"
	"github.com/14mdzk/goscratch/pkg/apperr"
)

type stubAuthUseCase struct {
	loginResp   *dto.LoginResponse
	loginErr    error
	refreshResp *dto.RefreshResponse
	refreshErr  error
	logoutErr   error

	lastLoginReq   dto.LoginRequest
	lastRefreshReq dto.RefreshRequest
	lastCallerID   string
	lastRefreshTok string
}

func (s *stubAuthUseCase) Login(_ context.Context, req dto.LoginRequest) (*dto.LoginResponse, error) {
	s.lastLoginReq = req
	return s.loginResp, s.loginErr
}

func (s *stubAuthUseCase) Refresh(_ context.Context, req dto.RefreshRequest) (*dto.RefreshResponse, error) {
	s.lastRefreshReq = req
	return s.refreshResp, s.refreshErr
}

func (s *stubAuthUseCase) Logout(_ context.Context, callerID, refreshToken string) error {
	s.lastCallerID = callerID
	s.lastRefreshTok = refreshToken
	return s.logoutErr
}

var _ usecase.UseCase = (*stubAuthUseCase)(nil)

func newTestAuthApp(uc usecase.UseCase) *fiber.App {
	app := fiber.New()
	h := NewHandler(uc)
	app.Post("/auth/login", h.Login)
	app.Post("/auth/refresh", h.Refresh)
	app.Post("/auth/logout", func(c *fiber.Ctx) error {
		if uid := c.Get("X-Test-User-ID"); uid != "" {
			c.Locals("user_id", uid)
		}
		return c.Next()
	}, h.Logout)
	return app
}

func decodeBody(t *testing.T, resp *http.Response) map[string]any {
	t.Helper()
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	var out map[string]any
	require.NoError(t, json.Unmarshal(body, &out))
	return out
}

func TestHandler_Login(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		uc := &stubAuthUseCase{
			loginResp: &dto.LoginResponse{
				AccessToken:  "access-tok",
				RefreshToken: "refresh-tok",
				ExpiresIn:    900,
				TokenType:    "Bearer",
				UserID:       "user-1",
			},
		}
		app := newTestAuthApp(uc)

		req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader([]byte(`{"email":"user@example.com","password":"password123"}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		body := decodeBody(t, resp)
		assert.Equal(t, true, body["success"])
		data := body["data"].(map[string]any)
		assert.Equal(t, "access-tok", data["access_token"])
		assert.Equal(t, "refresh-tok", data["refresh_token"])
		assert.Nil(t, data["user_id"], "UserID is json:\"-\" and must not be serialized")
		assert.Equal(t, "user@example.com", uc.lastLoginReq.Email)
	})

	t.Run("invalid_json", func(t *testing.T) {
		app := newTestAuthApp(&stubAuthUseCase{})
		req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader([]byte(`not-json`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("validation_error_missing_password", func(t *testing.T) {
		app := newTestAuthApp(&stubAuthUseCase{})
		req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader([]byte(`{"email":"user@example.com"}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("usecase_unauthorized", func(t *testing.T) {
		uc := &stubAuthUseCase{loginErr: apperr.ErrUnauthorized.WithMessage("invalid credentials")}
		app := newTestAuthApp(uc)

		req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader([]byte(`{"email":"user@example.com","password":"wrong"}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})
}

func TestHandler_Refresh(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		uc := &stubAuthUseCase{
			refreshResp: &dto.RefreshResponse{
				AccessToken:  "new-access",
				RefreshToken: "new-refresh",
				ExpiresIn:    900,
				TokenType:    "Bearer",
			},
		}
		app := newTestAuthApp(uc)

		req := httptest.NewRequest(http.MethodPost, "/auth/refresh", bytes.NewReader([]byte(`{"refresh_token":"old-refresh"}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "old-refresh", uc.lastRefreshReq.RefreshToken)
	})

	t.Run("missing_refresh_token", func(t *testing.T) {
		app := newTestAuthApp(&stubAuthUseCase{})
		req := httptest.NewRequest(http.MethodPost, "/auth/refresh", bytes.NewReader([]byte(`{}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("usecase_error", func(t *testing.T) {
		uc := &stubAuthUseCase{refreshErr: apperr.ErrUnauthorized}
		app := newTestAuthApp(uc)

		req := httptest.NewRequest(http.MethodPost, "/auth/refresh", bytes.NewReader([]byte(`{"refresh_token":"bad"}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})
}

func TestHandler_Logout(t *testing.T) {
	t.Run("missing_caller_id_returns_401", func(t *testing.T) {
		app := newTestAuthApp(&stubAuthUseCase{})
		req := httptest.NewRequest(http.MethodPost, "/auth/logout", bytes.NewReader([]byte(`{"refresh_token":"tok"}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("validation_error", func(t *testing.T) {
		app := newTestAuthApp(&stubAuthUseCase{})
		req := httptest.NewRequest(http.MethodPost, "/auth/logout", bytes.NewReader([]byte(`{}`)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-User-ID", "user-123")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("usecase_error", func(t *testing.T) {
		uc := &stubAuthUseCase{logoutErr: apperr.ErrInternal}
		app := newTestAuthApp(uc)
		req := httptest.NewRequest(http.MethodPost, "/auth/logout", bytes.NewReader([]byte(`{"refresh_token":"tok"}`)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-User-ID", "user-123")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	})

	t.Run("success", func(t *testing.T) {
		uc := &stubAuthUseCase{}
		app := newTestAuthApp(uc)
		req := httptest.NewRequest(http.MethodPost, "/auth/logout", bytes.NewReader([]byte(`{"refresh_token":"tok-1"}`)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-User-ID", "user-123")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "user-123", uc.lastCallerID)
		assert.Equal(t, "tok-1", uc.lastRefreshTok)
	})
}
