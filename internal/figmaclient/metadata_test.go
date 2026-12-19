// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package figmaclient

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const frameURL = "https://www.figma.com/design/ExampleKey/Plans?node-id=1-2"
const fixtureCredential = "fixture-value" // A non-credential sentinel used to verify redaction.

type localTransport struct {
	target *url.URL
	base   http.RoundTripper
}

func (t localTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	forwardedRequest := request.Clone(request.Context())
	forwardedRequest.URL.Scheme = t.target.Scheme
	forwardedRequest.URL.Host = t.target.Host
	return t.base.RoundTrip(forwardedRequest)
}

func fakeClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	address, err := url.Parse(server.URL)
	require.NoError(t, err)
	client, err := New(fixtureCredential, localTransport{target: address, base: http.DefaultTransport})
	require.NoError(t, err)
	return client
}

func TestFileMetadataShouldUseAuthenticatedFixedOriginAndReturnOpaqueVersion(t *testing.T) {
	calls := 0
	client := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		assert.Equal(t, "GET", r.Method)
		assert.Equal(t, "api.figma.com", r.Host)
		assert.Equal(t, "/v1/files/ExampleKey/meta", r.URL.Path)
		assert.Empty(t, r.URL.RawQuery)
		assert.Equal(t, fixtureCredential, r.Header.Get("X-Figma-Token"))
		_, err := fmt.Fprint(w, `{"file":{"version":"opaque-version","name":"ignored"},"other":true}`)
		assert.NoError(t, err)
	})
	metadata, err := client.FileMetadata(context.Background(), frameURL)
	require.NoError(t, err)
	assert.Equal(t, "opaque-version", metadata.Version)
	assert.Equal(t, 1, calls)
}

func TestFileMetadataShouldReportHTTPFailuresWithoutLeakingTokens(t *testing.T) {
	for _, status := range []int{301, 401, 403, 404, 429, 500} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			calls := 0
			client := fakeClient(t, func(w http.ResponseWriter, _ *http.Request) {
				calls++
				w.Header().Set("Retry-After", "17")
				w.Header().Set("Location", "https://attacker.invalid/"+fixtureCredential)
				w.WriteHeader(status)
				_, err := fmt.Fprint(w, fixtureCredential)
				assert.NoError(t, err)
			})
			_, err := client.FileMetadata(context.Background(), frameURL)
			require.Error(t, err)
			var failure *RequestError
			require.ErrorAs(t, err, &failure)
			assert.Equal(t, status, failure.StatusCode)
			assert.NotContains(t, err.Error(), fixtureCredential)
			assert.NotContains(t, err.Error(), "attacker.invalid")
			assert.Equal(t, 1, calls)
			if status == 429 {
				assert.Equal(t, 17*time.Second, failure.RetryAfter)
				assert.Contains(t, failure.Error(), "17s", "the human error must expose the supplied retry wait")
			}
		})
	}
}

func TestFileMetadataShouldRejectMalformedAndOversizedBodies(t *testing.T) {
	for name, body := range map[string]string{"invalid": "not JSON", "missing": `{"file":{}}`, "wrong type": `{"file":{"version":1}}`, "oversized": strings.Repeat("x", (1<<20)+1)} {
		t.Run(name, func(t *testing.T) {
			client := fakeClient(t, func(w http.ResponseWriter, _ *http.Request) { _, err := fmt.Fprint(w, body); assert.NoError(t, err) })
			_, err := client.FileMetadata(context.Background(), frameURL)
			require.Error(t, err)
			var failure *RequestError
			assert.ErrorAs(t, err, &failure)
			assert.Contains(t, err.Error(), "retry")
		})
	}
}

func TestNewShouldRejectMissingOrUnsafeCredentials(t *testing.T) {
	for _, credential := range []string{"", " ", "fixture\nvalue", "fixture\x00value"} {
		client, err := New(credential, nil)
		require.Error(t, err)
		assert.Nil(t, client)
		assert.Contains(t, err.Error(), "FIGMA_TOKEN")
	}
}

func TestFileMetadataShouldRejectInvalidSourcesBeforeSendingAndHonorCancellation(t *testing.T) {
	calls := 0
	client := fakeClient(t, func(w http.ResponseWriter, _ *http.Request) { calls++; w.WriteHeader(http.StatusNoContent) })
	_, err := client.FileMetadata(context.Background(), "https://secret.invalid/"+fixtureCredential)
	require.Error(t, err)
	assert.Zero(t, calls)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = client.FileMetadata(ctx, frameURL)
	require.Error(t, err)
	assert.True(t, errors.Is(err, context.Canceled))
	assert.Zero(t, calls)
	assert.NotContains(t, err.Error(), fixtureCredential)
}

type transportFunction func(*http.Request) (*http.Response, error)

func (f transportFunction) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

type failedBody struct{ cause error }

func (b failedBody) Read([]byte) (int, error) { return 0, b.cause }
func (failedBody) Close() error               { return nil }

func TestFileMetadataShouldPreserveAndRedactTransportAndReadCauses(t *testing.T) {
	for _, isReadFailure := range []bool{false, true} {
		t.Run(fmt.Sprint(isReadFailure), func(t *testing.T) {
			original := errors.New("connection failed for " + fixtureCredential)
			client, err := New(fixtureCredential, transportFunction(func(*http.Request) (*http.Response, error) {
				if !isReadFailure {
					return nil, original
				}
				return &http.Response{StatusCode: http.StatusOK, Body: failedBody{cause: original}}, nil
			}))
			require.NoError(t, err)
			_, err = client.FileMetadata(context.Background(), frameURL)
			require.Error(t, err)
			assert.ErrorIs(t, err, original)
			assert.Contains(t, err.Error(), "connection failed")
			assert.Contains(t, err.Error(), "[redacted]")
			assert.NotContains(t, fmt.Sprintf("%v %+v", err, err), fixtureCredential)
		})
	}
}

func TestFileMetadataShouldRefuseNilContextAndHandleInvalidRetryDelay(t *testing.T) {
	client := fakeClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "invalid")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	_, err := client.FileMetadata(nil, frameURL) //nolint:staticcheck // Exercise the public boundary's invalid-context refusal.
	require.Error(t, err)
	assert.Contains(t, err.Error(), "context")
	_, err = client.FileMetadata(context.Background(), frameURL)
	require.Error(t, err)
	var failure *RequestError
	require.ErrorAs(t, err, &failure)
	assert.Zero(t, failure.RetryAfter)
}

func TestClientShouldRedactCredentialsFromOrdinaryAndDebugFormatting(t *testing.T) {
	client, err := New(fixtureCredential, nil)
	require.NoError(t, err)
	for _, formatted := range []string{fmt.Sprint(client), fmt.Sprintf("%+v", client), fmt.Sprintf("%#v", client), fmt.Sprintf("%#v", *client)} {
		assert.NotEmpty(t, formatted)
		assert.NotContains(t, formatted, fixtureCredential)
	}
	failure := client.failure("Read the metadata again", fixtureReadFailure(fixtureCredential))
	assert.NotContains(t, fmt.Sprintf("%#v", failure), fixtureCredential, "debug output must not expand the retained original cause")
	assert.NotContains(t, fmt.Sprintf("%#v", *failure), fixtureCredential)
	assert.NotContains(t, fmt.Sprintf("%v %+v", *failure, *failure), fixtureCredential, "copied errors must retain safe ordinary formatting")
	assert.EqualError(t, errors.Unwrap(failure), fixtureCredential, "redaction must retain the original cause")
}

type fixtureReadFailure string

func (failure fixtureReadFailure) Error() string { return string(failure) }
