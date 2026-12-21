package graphql_endpoint_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	coderws "github.com/coder/websocket"
	graphql_endpoint "github.com/photoview/photoview/api/graphql/endpoint"
	"github.com/photoview/photoview/api/maintenance"
	"github.com/stretchr/testify/require"
)

func TestGraphqlWebSocketOperationsRejectMaintenanceAndResumeAfter(t *testing.T) {
	gate := maintenance.NewGate()
	endpoint := graphql_endpoint.GraphqlEndpoint(nil, gate)
	srv := httptest.NewServer(http.HandlerFunc(endpoint.ServeHTTP))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := coderws.Dial(ctx, strings.Replace(srv.URL, "http://", "ws://", 1), &coderws.DialOptions{
		Subprotocols: []string{"graphql-ws"},
	})
	require.NoError(t, err)
	defer conn.Close(coderws.StatusNormalClosure, "")

	writeMessage := func(value any) {
		t.Helper()
		data, err := json.Marshal(value)
		require.NoError(t, err)
		require.NoError(t, conn.Write(ctx, coderws.MessageText, data))
	}
	readMessage := func() map[string]any {
		t.Helper()
		_, data, err := conn.Read(ctx)
		require.NoError(t, err)
		var message map[string]any
		require.NoError(t, json.Unmarshal(data, &message))
		return message
	}
	readDataPayload := func(id string) map[string]any {
		t.Helper()
		for {
			message := readMessage()
			if message["type"] == "data" && message["id"] == id {
				payload, ok := message["payload"].(map[string]any)
				require.True(t, ok)
				return payload
			}
		}
	}

	writeMessage(map[string]any{"type": "connection_init"})
	for {
		message := readMessage()
		if message["type"] == "connection_ack" {
			break
		}
	}

	require.NoError(t, gate.Begin(context.Background()))
	writeMessage(map[string]any{
		"id":      "blocked",
		"type":    "start",
		"payload": map[string]any{"query": "query { __typename }"},
	})

	blocked := readDataPayload("blocked")
	errs, ok := blocked["errors"].([]any)
	require.True(t, ok)
	require.NotEmpty(t, errs)
	firstErr, ok := errs[0].(map[string]any)
	require.True(t, ok)
	require.Contains(t, firstErr["message"], "service temporarily unavailable during database restore")
	require.Nil(t, blocked["data"])

	gate.End()
	writeMessage(map[string]any{
		"id":      "allowed",
		"type":    "start",
		"payload": map[string]any{"query": "query { __typename }"},
	})
	allowed := readDataPayload("allowed")
	require.NotContains(t, allowed, "errors")
	data, ok := allowed["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "Query", data["__typename"])

	beginCtx, cancelBegin := context.WithTimeout(context.Background(), time.Second)
	defer cancelBegin()
	require.NoError(t, gate.Begin(beginCtx))
	gate.End()
}
