package todoist

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

var (
	FindFailed = errors.New("Find Failed")
)

var (
	Server = "https://api.todoist.com/api/v1/"
)

// APIError is returned when the Todoist API responds with a non-success
// status. StatusCode lets callers distinguish, e.g., a rejected token
// (401/403) from other failures.
type APIError struct {
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	return e.Message
}

// IsAuthError reports whether err is an API response rejecting the
// credentials (401 Unauthorized or 403 Forbidden).
func IsAuthError(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	return apiErr.StatusCode == http.StatusUnauthorized || apiErr.StatusCode == http.StatusForbidden
}

func ParseAPIError(prefix string, resp *http.Response) error {
	errMsg := fmt.Sprintf("%s: %s", prefix, resp.Status)
	var e struct {
		Error string `json:"error"`
	}

	bodyBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	json.Unmarshal(bodyBytes, &e)
	if e.Error != "" {
		errMsg = fmt.Sprintf("%s: %s", errMsg, e.Error)
	} else if len(bodyBytes) > 0 {
		errMsg = fmt.Sprintf("%s: %s", errMsg, string(bodyBytes))
	}

	return &APIError{StatusCode: resp.StatusCode, Message: errMsg}
}
