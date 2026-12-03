package todoist

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func withServer(t *testing.T, handler http.HandlerFunc) {
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	orig := Server
	Server = server.URL
	t.Cleanup(func() { Server = orig })
}

func TestFetchUser_ReturnsUserAndSendsToken(t *testing.T) {
	var gotAuth, gotResources string
	withServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		r.ParseForm()
		gotResources = r.Form.Get("resource_types")
		w.Write([]byte(`{"user": {"email": "a@example.com", "full_name": "A B"}}`))
	})

	client := NewClient(&Config{AccessToken: "tok"})
	user, err := client.FetchUser(context.Background())

	assert.NoError(t, err)
	assert.Equal(t, "a@example.com", user.Email)
	assert.Equal(t, "A B", user.FullName)
	assert.Equal(t, "Bearer tok", gotAuth)
	assert.Equal(t, `["user"]`, gotResources)
	assert.Nil(t, client.Store, "FetchUser must not touch the store")
}

func TestFetchUser_RejectedTokenIsAuthError(t *testing.T) {
	withServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})

	_, err := NewClient(&Config{AccessToken: "bad"}).FetchUser(context.Background())

	assert.Error(t, err)
	assert.True(t, IsAuthError(err))
}

func TestFetchUser_ServerErrorIsNotAuthError(t *testing.T) {
	withServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})

	_, err := NewClient(&Config{AccessToken: "tok"}).FetchUser(context.Background())

	assert.Error(t, err)
	assert.False(t, IsAuthError(err))
}

func TestIsAuthError(t *testing.T) {
	assert.True(t, IsAuthError(&APIError{StatusCode: 401}))
	assert.True(t, IsAuthError(&APIError{StatusCode: 403}))
	assert.False(t, IsAuthError(&APIError{StatusCode: 400}))
	assert.False(t, IsAuthError(errors.New("dial tcp: no route to host")))
	assert.False(t, IsAuthError(nil))
}
