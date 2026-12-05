package controller

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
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
