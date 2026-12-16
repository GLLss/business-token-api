package api

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"business-token-api/internal/identity"
)

func TestRequirePermissionReturnsForbidden(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/keys", func(c *gin.Context) {
		c.Set("role", identity.RoleUser)
		requirePermission("finance:read")(c)
		if c.IsAborted() {
			return
		}
		c.Status(http.StatusOK)
	})

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/keys", nil))

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", recorder.Code)
	}
}

func TestRequirePermissionAllowsUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/keys", func(c *gin.Context) {
		c.Set("role", identity.RoleUser)
		requirePermission("apikey:read")(c)
		if c.IsAborted() {
			return
		}
		c.Status(http.StatusOK)
	})

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/keys", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
}

func TestRegisterValidatesRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/api/auth/register", register(&identity.Store{}))

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/auth/register", nil))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing body, got %d", recorder.Code)
	}

	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/auth/register",
		bytes.NewReader(mustJSON(map[string]any{"phone": "13800138000", "code": "123456", "email": "invalid"}))))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid email, got %d", recorder.Code)
	}
}

func TestSeatEndpointsValidateParameters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/organizations/:id/seats", allocateOrganizationSeat(&identity.Store{}))
	router.DELETE("/organizations/:id/seats/:seat_id", releaseOrganizationSeat(&identity.Store{}))

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/organizations/abc/seats", nil))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid org id, got %d", recorder.Code)
	}

	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/organizations/1/seats",
		bytes.NewReader(mustJSON(map[string]any{"phone": ""}))))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing phone, got %d", recorder.Code)
	}

	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodDelete, "/organizations/1/seats/xyz", nil))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid seat id, got %d", recorder.Code)
	}
}

func TestLoginRequiresPhoneOrEmailCredentials(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/api/auth/login", login(&identity.Store{}))

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/auth/login",
		bytes.NewReader(mustJSON(map[string]any{}))))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when no credentials provided, got %d", recorder.Code)
	}
}
