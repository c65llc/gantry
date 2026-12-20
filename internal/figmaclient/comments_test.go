// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package figmaclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCommentsReadOneFixedOriginAndPreserveRecordedResponse(t *testing.T) {
	const response = `{"comments":[{"id":"root-1","message":"#gantry Review"}]}`
	calls := 0
	client := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "api.figma.com", r.Host)
		assert.Equal(t, "/v1/files/ExampleKey/comments", r.URL.Path)
		assert.Empty(t, r.URL.RawQuery)
		assert.Equal(t, fixtureCredential, r.Header.Get("X-Figma-Token"))
		_, err := fmt.Fprint(w, response)
		assert.NoError(t, err)
	})
	data, err := client.Comments(context.Background(), "ExampleKey")
	require.NoError(t, err)
	require.JSONEq(t, response, string(data))
	require.Equal(t, 1, calls)
	_, err = client.Comments(context.Background(), "../outside")
	require.Error(t, err)
	require.Equal(t, 1, calls)
}

func TestCommentsAcceptBoundedLargeResponseAndRefuseOversize(t *testing.T) {
	for _, size := range []int{2 << 20, 17 << 20} {
		client := fakeClient(t, func(w http.ResponseWriter, _ *http.Request) {
			_, err := fmt.Fprint(w, `{"comments":[],"padding":"`+strings.Repeat("a", size)+`"}`)
			assert.NoError(t, err)
		})
		data, err := client.Comments(context.Background(), "ExampleKey")
		if size > 16<<20 {
			require.ErrorContains(t, err, "16 MiB")
			require.Empty(t, data)
		} else {
			require.NoError(t, err)
			require.NotEmpty(t, data)
		}
	}
}

func TestReplyUsesStructuredRequestAndDoesNotRetry(t *testing.T) {
	calls := 0
	client := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/v1/files/ExampleKey/comments", r.URL.Path)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		assert.Equal(t, fixtureCredential, r.Header.Get("X-Figma-Token"))
		var posted map[string]string
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&posted))
		assert.Equal(t, map[string]string{"message": "Imported as Gantry defect D-0005.", "comment_id": "root-1"}, posted)
		_, err := fmt.Fprint(w, `{"id":"reply-1","message":"Imported as Gantry defect D-0005."}`)
		assert.NoError(t, err)
	})
	require.NoError(t, client.ReplyToComment(context.Background(), "ExampleKey", "root-1", "Imported as Gantry defect D-0005."))
	require.Equal(t, 1, calls)
	for _, invalid := range []struct{ file, id, message string }{{"../key", "root-1", "ok"}, {"ExampleKey", "../root", "ok"}, {"ExampleKey", "root-1", ""}} {
		require.Error(t, client.ReplyToComment(context.Background(), invalid.file, invalid.id, invalid.message))
	}
	require.Equal(t, 1, calls)
	calls = 0
	throttled := fakeClient(t, func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.Header().Set("Retry-After", "19")
		w.WriteHeader(429)
		_, err := fmt.Fprint(w, fixtureCredential)
		assert.NoError(t, err)
	})
	err := throttled.ReplyToComment(context.Background(), "ExampleKey", "root-1", "Review")
	var failure *RequestError
	require.ErrorAs(t, err, &failure)
	require.Equal(t, 19*time.Second, failure.RetryAfter)
	require.NotContains(t, err.Error(), fixtureCredential)
	require.Equal(t, 1, calls)
}

func TestReplyRequiresAcknowledgementAndAcceptsCreated(t *testing.T) {
	for _, fixture := range []struct {
		status int
		body   string
		valid  bool
	}{{200, `{"id":""}`, false}, {201, `{"id":"reply-1"}`, true}} {
		client := fakeClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(fixture.status)
			_, err := fmt.Fprint(w, fixture.body)
			assert.NoError(t, err)
		})
		err := client.ReplyToComment(context.Background(), "ExampleKey", "root-1", "Review")
		if fixture.valid {
			require.NoError(t, err)
		} else {
			require.ErrorContains(t, err, "Check the comment before retrying")
		}
	}
}
