package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	chatapi "github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/chat"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
)

// TranslateError is a failed translation request. Status is the HTTP status
// when the server answered; Code and Message are what its REST error envelope
// said; Cause is the failure that got no answer, when there was one.
type TranslateError struct {
	Status  int
	Code    string
	Message string
	Cause   error
}

// Error says what failed, with the HTTP status, the REST error's code and
// message, and the transport failure when there was no answer.
func (e *TranslateError) Error() string {
	msg := "Could not translate the message"
	if e.Status != 0 {
		msg += fmt.Sprintf(": HTTP %d", e.Status)
		if text := http.StatusText(e.Status); text != "" {
			msg += " " + text
		}
	}
	if e.Code != "" {
		msg += ": " + e.Code
	}
	if e.Message != "" {
		msg += ": " + e.Message
	}
	if e.Cause != nil {
		msg += ": " + e.Cause.Error()
	}
	return msg
}

// Unwrap makes errors.Is and errors.As see the transport failure.
func (e *TranslateError) Unwrap() error { return e.Cause }

// Translate posts text to the server's POST /api/v1/chat/translate route
// with the target language to and the model and provider the open chat runs
// on, through the generated REST client, and returns the translated text of
// the REST envelope's data.translatedText. The request carries the auth
// service's access token; a 401 answer refreshes it once through the auth
// service and retries the request.
func (s *Service) Translate(ctx context.Context, model, provider, text, to string) (string, error) {
	if s == nil || s.auth == nil {
		return "", auth.ErrSignedOut
	}
	translated, err := s.translateAttempt(ctx, model, provider, text, to)
	var translateErr *TranslateError
	if err != nil && errors.As(err, &translateErr) &&
		translateErr.Status == http.StatusUnauthorized && ctx.Err() == nil {
		if rerr := s.auth.Refresh(ctx); rerr != nil {
			return "", rerr
		}
		translated, err = s.translateAttempt(ctx, model, provider, text, to)
	}
	return translated, err
}

// translateAttempt gets a currently valid access token and requests the
// translate route with it, reading the translated text from the REST
// envelope.
func (s *Service) translateAttempt(ctx context.Context, model, provider, text, to string) (string, error) {
	token, err := s.auth.AccessToken(ctx)
	if err != nil {
		return "", err
	}
	bearer := func(_ context.Context, req *http.Request) error {
		req.Header.Set("Authorization", "Bearer "+token)
		return nil
	}
	client, err := chatapi.NewClientWithResponses(
		s.auth.ServerURL(),
		chatapi.WithHTTPClient(s.httpClient),
		chatapi.WithRequestEditorFn(bearer),
	)
	if err != nil {
		return "", &TranslateError{Cause: err}
	}
	resp, err := client.ChatCreateTranslateWithResponse(ctx, nil, chatapi.ChatCreateTranslateJSONRequestBody{
		Model:    &model,
		Provider: &provider,
		Text:     text,
		To:       to,
	})
	if err != nil {
		return "", &TranslateError{Cause: err}
	}
	if resp.StatusCode() == http.StatusOK && resp.JSON200 != nil {
		if !bool(resp.JSON200.Success) {
			message := ""
			if resp.JSON200.Message != nil {
				message = strings.TrimSpace(*resp.JSON200.Message)
			}
			return "", &TranslateError{
				Status:  resp.StatusCode(),
				Message: firstTranslateMessage(message, "the server rejected the translation"),
			}
		}
		return resp.JSON200.Data.TranslatedText, nil
	}
	if resp.StatusCode() == http.StatusOK {
		return "", &TranslateError{Status: http.StatusOK, Message: "the server sent no translation"}
	}
	return "", translateResponseError(resp)
}

// translateResponseError builds the error for a non-200 answer of the
// translate route: the HTTP status, the REST error envelope's code and
// message, or a short excerpt of a body that is not the expected envelope.
func translateResponseError(resp *chatapi.ChatCreateTranslateResponse) *TranslateError {
	e := &TranslateError{Status: resp.StatusCode()}
	if apiErr := translateAPIError(resp); apiErr != nil {
		e.Code = strings.TrimSpace(string(apiErr.Code))
		e.Message = firstTranslateMessage(apiErr.Message, apiErr.Error)
	}
	if e.Message == "" {
		var env struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Error   string `json:"error"`
		}
		if json.Unmarshal(resp.Body, &env) == nil {
			if e.Code == "" {
				e.Code = strings.TrimSpace(env.Code)
			}
			e.Message = firstTranslateMessage(env.Message, env.Error)
		}
	}
	if e.Message == "" {
		if text := excerpt(resp.Body); text != "" {
			e.Message = text
		}
	}
	return e
}

// translateAPIError returns the REST error envelope the generated client
// parsed for resp's status, or nil for a status it does not declare or a
// body it could not read.
func translateAPIError(resp *chatapi.ChatCreateTranslateResponse) *chatapi.ApiError {
	switch resp.StatusCode() {
	case http.StatusBadRequest:
		return resp.JSON400
	case http.StatusUnauthorized:
		return resp.JSON401
	case http.StatusForbidden:
		return resp.JSON403
	case http.StatusTooManyRequests:
		return resp.JSON429
	case http.StatusInternalServerError:
		return resp.JSON500
	}
	return nil
}

// firstTranslateMessage returns the first of values that has text.
func firstTranslateMessage(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
