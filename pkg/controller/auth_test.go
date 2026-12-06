package controller

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/validator"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAuthController_IsSecureRequest(t *testing.T) {
	e := echo.New()

	// In dev mode, cookies must never be marked Secure even over TLS or X-Forwarded-Proto: https.
	devAC := &authController{cfg: &config.Config{Config: model.Config{EnvConfig: model.EnvConfig{Dev: true}}}}
	req := httptest.NewRequest(http.MethodGet, "https://localhost:8080/api/v2/auth/signin", nil)
	req.TLS = &tls.ConnectionState{}
	req.Header.Set("X-Forwarded-Proto", "https")
	c := e.NewContext(req, httptest.NewRecorder())
	assert.False(t, devAC.isSecureRequest(c))

	// Outside dev mode, TLS or X-Forwarded-Proto: https marks cookies Secure.
	prodAC := &authController{cfg: &config.Config{Config: model.Config{EnvConfig: model.EnvConfig{Dev: false}}}}
	assert.True(t, prodAC.isSecureRequest(c))

	plainReq := httptest.NewRequest(http.MethodGet, "http://localhost:8080/api/v2/auth/signin", nil)
	plainCtx := e.NewContext(plainReq, httptest.NewRecorder())
	assert.False(t, prodAC.isSecureRequest(plainCtx))
}

func TestBindHandleParam_PostWithJSONBodyAndQueryHandle(t *testing.T) {
	e := echo.New()
	e.Validator = validator.New()

	req := httptest.NewRequest(http.MethodPost, "/api/v2/user-profile/follow?handle=alice@example.com", strings.NewReader("{}"))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	c := e.NewContext(req, httptest.NewRecorder())

	handle, err := bindHandleParam(c)
	require.NoError(t, err)
	assert.Equal(t, "alice@example.com", handle)
}
