package services

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/medama-io/medama/api"
	"github.com/medama-io/medama/model"
)

// testerEnvSecureCookie reports whether the login/logout request arrived
// over real HTTPS. tester-env overlay: Secure cookies are dropped by
// browsers on plain http (local browser MCP testing), so only set Secure
// when the request is actually TLS (or behind an https-terminating proxy).
// Revert: delete this helper and hard-code Secure: true in both handlers.
func testerEnvSecureCookie(ctx context.Context) bool {
	req, ok := ctx.Value(model.RequestKeyBody).(*http.Request)
	if !ok || req == nil {
		return false
	}
	if req.TLS != nil {
		return true
	}
	// Respect standard proxy headers when deployed behind HTTPS termination.
	if req.Header.Get("X-Forwarded-Proto") == "https" {
		return true
	}
	return false
}

func (h *Handler) PostAuthLogin(
	ctx context.Context,
	req *api.AuthLogin,
) (api.PostAuthLoginRes, error) {
	// Check email and password.
	user, err := h.db.GetUserByUsername(ctx, req.Username)
	if err != nil {
		if errors.Is(err, model.ErrUserNotFound) {
			return ErrUnauthorised(model.ErrUserNotFound), nil
		}

		return ErrInternalServerError(err), nil
	}

	// Compare password hashes.
	match, err := h.auth.ComparePasswords(req.Password, user.Password)
	if err != nil {
		return ErrInternalServerError(err), nil
	}

	if !match {
		return ErrUnauthorised(model.ErrUserNotFound), nil
	}

	// Create session.
	cookie, err := h.auth.CreateSession(ctx, user.ID)
	if err != nil {
		return ErrInternalServerError(err), nil
	}
	cookie.Secure = testerEnvSecureCookie(ctx)

	return &api.PostAuthLoginOK{
		SetCookie: cookie.String(),
	}, nil
}

func (h *Handler) PostAuthLogout(
	ctx context.Context,
	params api.PostAuthLogoutParams,
) (api.PostAuthLogoutRes, error) {
	h.auth.RevokeSession(ctx, params.MeSess)

	// Expire cookie.
	cookie := &http.Cookie{
		Name:     model.SessionCookieName,
		Path:     "/",
		HttpOnly: true,
		Secure:   testerEnvSecureCookie(ctx),
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Unix(0, 0),
	}

	return &api.PostAuthLogoutNoContent{
		SetCookie: cookie.String(),
	}, nil
}
