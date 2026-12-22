package graphql_endpoint_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	graphql_endpoint "github.com/photoview/photoview/api/graphql/endpoint"
	"github.com/photoview/photoview/api/test_utils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	test_utils.UnitTestRun(m)
}

func TestGraphqlEndpoint(t *testing.T) {
	db := test_utils.DatabaseTest(t)

	t.Run("creates server successfully", func(t *testing.T) {
		server := graphql_endpoint.GraphqlEndpoint(db, nil)
		assert.NotNil(t, server)
	})
}

func TestGraphqlEndpointReturnsLoginRetryAfter(t *testing.T) {
	db := test_utils.DatabaseTest(t)
	handler := graphql_endpoint.GraphqlEndpoint(db, nil)

	body := []byte(`{"query":"mutation { authorizeUser(username: \"nobody\", password: \"wrong\") { success status retryAfterSeconds } }"}`)

	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodPost, "/graphql", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "203.0.113.50:4321"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		var response struct {
			Data struct {
				AuthorizeUser struct {
					Success           bool   `json:"success"`
					Status            string `json:"status"`
					RetryAfterSeconds int    `json:"retryAfterSeconds"`
				} `json:"authorizeUser"`
			} `json:"data"`
			Errors []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response), rec.Body.String())
		require.Empty(t, response.Errors, rec.Body.String())
		require.False(t, response.Data.AuthorizeUser.Success)

		if i < 4 {
			require.Equal(t, "invalid credentials", response.Data.AuthorizeUser.Status)
			require.Zero(t, response.Data.AuthorizeUser.RetryAfterSeconds)
		} else {
			require.Equal(t, "too many login attempts", response.Data.AuthorizeUser.Status)
			require.Equal(t, 3600, response.Data.AuthorizeUser.RetryAfterSeconds)
		}
	}
}
