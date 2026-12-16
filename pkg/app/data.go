package app

import (
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/invopop/ctxi18n"

	"github.com/labstack/echo/v5"
)

func (a *App) setContext(ctx *echo.Context) {
	ctx.Set("version", &a.Version)
	ctx.Set("config", a.Config)
	ctx.Set("echo", a.echo)
	ctx.Set("sessionManager", a.sessionManager)

	lctx, _ := ctxi18n.WithLocale(ctx.Request().Context(), langFromContextString(ctx))
	if lctx == nil {
		lctx, _ = ctxi18n.WithLocale(ctx.Request().Context(), "en")
	}

	ctx.SetRequest(ctx.Request().WithContext(lctx))
}

func (a *App) setContextUser(c *echo.Context, user *model.User) {
	c.Set("user_language", user.Language)
	c.Set("user_info", user)
}

func (a *App) getCurrentUser(c *echo.Context) *model.User {
	d := c.Get("user_info")

	u, ok := d.(*model.User)
	if !ok {
		u = model.AnonymousUser()
	}

	u.SetContext(c.Request().Context())

	return u
}
