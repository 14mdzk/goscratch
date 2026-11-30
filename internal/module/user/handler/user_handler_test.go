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

	"github.com/14mdzk/goscratch/internal/module/user/dto"
	"github.com/14mdzk/goscratch/internal/module/user/usecase"
	shareddomain "github.com/14mdzk/goscratch/internal/shared/domain"
	"github.com/14mdzk/goscratch/pkg/apperr"
)

type stubUserUseCase struct {
	userResp       *dto.UserResponse
	listResp       shareddomain.CursorPage[dto.UserResponse]
	err            error
	lastID         string
	lastListReq    dto.ListUsersRequest
	lastCreateReq  dto.CreateUserRequest
	lastUpdateReq  dto.UpdateUserRequest
	lastPasswordID string
}

func (s *stubUserUseCase) GetByID(_ context.Context, id string) (*dto.UserResponse, error) {
	s.lastID = id
	return s.userResp, s.err
}

func (s *stubUserUseCase) List(_ context.Context, req dto.ListUsersRequest) (shareddomain.CursorPage[dto.UserResponse], error) {
	s.lastListReq = req
	return s.listResp, s.err
}

func (s *stubUserUseCase) Create(_ context.Context, req dto.CreateUserRequest) (*dto.UserResponse, error) {
	s.lastCreateReq = req
	return s.userResp, s.err
}

func (s *stubUserUseCase) Update(_ context.Context, id string, req dto.UpdateUserRequest) (*dto.UserResponse, error) {
	s.lastID = id
	s.lastUpdateReq = req
	return s.userResp, s.err
}

func (s *stubUserUseCase) ChangePassword(_ context.Context, id string, _ dto.ChangePasswordRequest) error {
	s.lastPasswordID = id
	return s.err
}

func (s *stubUserUseCase) Delete(_ context.Context, id string) error {
	s.lastID = id
	return s.err
}

func (s *stubUserUseCase) Activate(_ context.Context, id string) error {
	s.lastID = id
	return s.err
}

func (s *stubUserUseCase) Deactivate(_ context.Context, id string) error {
	s.lastID = id
	return s.err
}

var _ usecase.UseCase = (*stubUserUseCase)(nil)

func newTestUserApp(uc usecase.UseCase) *fiber.App {
	app := fiber.New()
	h := NewHandler(uc)

	injectUser := func(c *fiber.Ctx) error {
		if uid := c.Get("X-Test-User-ID"); uid != "" {
			c.Locals("user_id", uid)
		}
		return c.Next()
	}

	app.Get("/users/me", injectUser, h.GetMe)
	app.Put("/users/me/password", injectUser, h.ChangePassword)
	app.Get("/users", h.List)
	app.Get("/users/:id", h.GetByID)
	app.Post("/users", h.Create)
	app.Put("/users/:id", h.Update)
	app.Delete("/users/:id", h.Delete)
	app.Post("/users/:id/activate", h.Activate)
	app.Post("/users/:id/deactivate", h.Deactivate)
	return app
}

func decodeUserBody(t *testing.T, resp *http.Response) map[string]any {
	t.Helper()
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	if len(body) == 0 {
		return nil
	}
	var out map[string]any
	require.NoError(t, json.Unmarshal(body, &out))
	return out
}

func sampleUser() *dto.UserResponse {
	return &dto.UserResponse{
		ID:       "01234567-89ab-cdef-0123-456789abcdef",
		Email:    "user@example.com",
		Name:     "Test User",
		IsActive: true,
	}
}

func TestHandler_GetByID(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		uc := &stubUserUseCase{userResp: sampleUser()}
		app := newTestUserApp(uc)

		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/users/u-1", nil))
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "u-1", uc.lastID)
	})

	t.Run("not_found", func(t *testing.T) {
		uc := &stubUserUseCase{err: apperr.ErrNotFound}
		app := newTestUserApp(uc)

		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/users/missing", nil))
		require.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

func TestHandler_List(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		uc := &stubUserUseCase{
			listResp: shareddomain.CursorPage[dto.UserResponse]{
				Items:          []dto.UserResponse{*sampleUser()},
				PaginationMeta: shareddomain.PaginationMeta{HasMore: true},
			},
		}
		app := newTestUserApp(uc)

		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/users?limit=10", nil))
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, 10, uc.lastListReq.Limit)
		body := decodeUserBody(t, resp)
		assert.Equal(t, true, body["success"])
	})

	t.Run("limit_exceeds_max_returns_400", func(t *testing.T) {
		app := newTestUserApp(&stubUserUseCase{})
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/users?limit=500", nil))
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("usecase_error", func(t *testing.T) {
		uc := &stubUserUseCase{err: apperr.ErrInternal}
		app := newTestUserApp(uc)

		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/users", nil))
		require.NoError(t, err)
		assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	})
}

func TestHandler_Create(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		uc := &stubUserUseCase{userResp: sampleUser()}
		app := newTestUserApp(uc)

		req := httptest.NewRequest(http.MethodPost, "/users", bytes.NewReader([]byte(`{"email":"user@example.com","password":"password123","name":"Test User"}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusCreated, resp.StatusCode)
		assert.Equal(t, "user@example.com", uc.lastCreateReq.Email)
	})

	t.Run("validation_error", func(t *testing.T) {
		app := newTestUserApp(&stubUserUseCase{})
		req := httptest.NewRequest(http.MethodPost, "/users", bytes.NewReader([]byte(`{"email":"bad","password":"short","name":"A"}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("conflict", func(t *testing.T) {
		uc := &stubUserUseCase{err: apperr.ErrConflict}
		app := newTestUserApp(uc)

		req := httptest.NewRequest(http.MethodPost, "/users", bytes.NewReader([]byte(`{"email":"user@example.com","password":"password123","name":"Test User"}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusConflict, resp.StatusCode)
	})
}

func TestHandler_Update(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		uc := &stubUserUseCase{userResp: sampleUser()}
		app := newTestUserApp(uc)

		req := httptest.NewRequest(http.MethodPut, "/users/u-1", bytes.NewReader([]byte(`{"name":"Updated Name"}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "u-1", uc.lastID)
		assert.Equal(t, "Updated Name", uc.lastUpdateReq.Name)
	})

	t.Run("validation_error", func(t *testing.T) {
		app := newTestUserApp(&stubUserUseCase{})
		req := httptest.NewRequest(http.MethodPut, "/users/u-1", bytes.NewReader([]byte(`{"email":"not-an-email"}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("not_found", func(t *testing.T) {
		uc := &stubUserUseCase{err: apperr.ErrNotFound}
		app := newTestUserApp(uc)

		req := httptest.NewRequest(http.MethodPut, "/users/u-1", bytes.NewReader([]byte(`{"name":"Updated Name"}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

func TestHandler_ChangePassword(t *testing.T) {
	t.Run("missing_user_id_returns_401", func(t *testing.T) {
		app := newTestUserApp(&stubUserUseCase{})
		req := httptest.NewRequest(http.MethodPut, "/users/me/password", bytes.NewReader([]byte(`{"current_password":"old","new_password":"newpassword123"}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("validation_error", func(t *testing.T) {
		app := newTestUserApp(&stubUserUseCase{})
		req := httptest.NewRequest(http.MethodPut, "/users/me/password", bytes.NewReader([]byte(`{"current_password":"old","new_password":"123"}`)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-User-ID", "u-me")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("usecase_error", func(t *testing.T) {
		uc := &stubUserUseCase{err: apperr.ErrBadRequest}
		app := newTestUserApp(uc)
		req := httptest.NewRequest(http.MethodPut, "/users/me/password", bytes.NewReader([]byte(`{"current_password":"old","new_password":"newpassword123"}`)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-User-ID", "u-me")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("success", func(t *testing.T) {
		uc := &stubUserUseCase{}
		app := newTestUserApp(uc)
		req := httptest.NewRequest(http.MethodPut, "/users/me/password", bytes.NewReader([]byte(`{"current_password":"old","new_password":"newpassword123"}`)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-User-ID", "u-me")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "u-me", uc.lastPasswordID)
	})
}

func TestHandler_GetMe(t *testing.T) {
	t.Run("missing_user_id_returns_401", func(t *testing.T) {
		app := newTestUserApp(&stubUserUseCase{})
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/users/me", nil))
		require.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("usecase_error", func(t *testing.T) {
		uc := &stubUserUseCase{err: apperr.ErrNotFound}
		app := newTestUserApp(uc)
		req := httptest.NewRequest(http.MethodGet, "/users/me", nil)
		req.Header.Set("X-Test-User-ID", "u-me")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})

	t.Run("success", func(t *testing.T) {
		uc := &stubUserUseCase{userResp: sampleUser()}
		app := newTestUserApp(uc)
		req := httptest.NewRequest(http.MethodGet, "/users/me", nil)
		req.Header.Set("X-Test-User-ID", "u-me")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "u-me", uc.lastID)
	})
}

func TestHandler_DeleteActivateDeactivate(t *testing.T) {
	t.Run("delete_success_and_error", func(t *testing.T) {
		uc := &stubUserUseCase{}
		app := newTestUserApp(uc)
		resp, err := app.Test(httptest.NewRequest(http.MethodDelete, "/users/u-1", nil))
		require.NoError(t, err)
		assert.Equal(t, http.StatusNoContent, resp.StatusCode)
		assert.Equal(t, "u-1", uc.lastID)

		uc.err = apperr.ErrNotFound
		resp, err = app.Test(httptest.NewRequest(http.MethodDelete, "/users/u-1", nil))
		require.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})

	t.Run("activate_success_and_error", func(t *testing.T) {
		uc := &stubUserUseCase{}
		app := newTestUserApp(uc)
		resp, err := app.Test(httptest.NewRequest(http.MethodPost, "/users/u-2/activate", nil))
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "u-2", uc.lastID)

		uc.err = apperr.ErrNotFound
		resp, err = app.Test(httptest.NewRequest(http.MethodPost, "/users/u-2/activate", nil))
		require.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})

	t.Run("deactivate_success_and_error", func(t *testing.T) {
		uc := &stubUserUseCase{}
		app := newTestUserApp(uc)
		resp, err := app.Test(httptest.NewRequest(http.MethodPost, "/users/u-3/deactivate", nil))
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "u-3", uc.lastID)

		uc.err = apperr.ErrNotFound
		resp, err = app.Test(httptest.NewRequest(http.MethodPost, "/users/u-3/deactivate", nil))
		require.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}
