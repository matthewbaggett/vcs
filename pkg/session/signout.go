package session

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// SignOut ends a session on the server. It then asks whether the server still takes the
// session, so a nil error means that it does not. It sends the remember cookie too, but Forgejo
// 17 keeps that cookie valid until its end date.
func SignOut(ctx context.Context, baseURL, name, value string, remember Cookie) error {
	baseURL = strings.TrimRight(baseURL, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/user/logout", nil)
	if err != nil {
		return err
	}
	req.AddCookie(&http.Cookie{Name: name, Value: value})
	if remember.Value != "" {
		req.AddCookie(&http.Cookie{Name: remember.Name, Value: remember.Value})
	}
	sameOrigin(req, baseURL)
	resp, err := client().Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	err = Check(ctx, baseURL, name, value)
	switch {
	case errors.Is(err, ErrNoSession):
		return nil
	case err != nil:
		return err
	}
	return fmt.Errorf("the server still takes the session after the sign-out (HTTP %d)", resp.StatusCode)
}
