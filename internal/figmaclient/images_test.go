// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package figmaclient

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRenderImagesShouldBatchFramesAtOneVersionAndScale(t *testing.T) {
	calls := 0
	client := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		assert.Equal(t, "api.figma.com", r.Host)
		assert.Equal(t, "/v1/images/ExampleKey", r.URL.Path)
		assert.Equal(t, "1:2,3:4", r.URL.Query().Get("ids"))
		assert.Equal(t, "opaque/+version", r.URL.Query().Get("version"))
		assert.Equal(t, "2", r.URL.Query().Get("scale"))
		assert.Equal(t, "png", r.URL.Query().Get("format"))
		assert.Equal(t, "true", r.URL.Query().Get("use_absolute_bounds"))
		assert.Equal(t, fixtureCredential, r.Header.Get("X-Figma-Token"))
		_, err := fmt.Fprint(w, `{"err":null,"images":{"1:2":"https://cdn.figma.com/one.png?signature=private-signature","3:4":"https://cdn.figma.com/two.png"}}`)
		assert.NoError(t, err)
	})
	images, err := client.RenderImages(context.Background(), []string{frameURL, strings.Replace(frameURL, "1-2", "3-4", 1), frameURL}, "opaque/+version", 2)
	require.NoError(t, err)
	require.Len(t, images, 2)
	assert.Equal(t, 1, calls)
	assert.Equal(t, "https://cdn.figma.com/one.png?signature=private-signature", images["1:2"].address)
	assert.NotContains(t, fmt.Sprintf("%v %+v %#v", images["1:2"], images["1:2"], images["1:2"]), "private-signature")
	encoded, err := json.Marshal(images["1:2"])
	require.NoError(t, err)
	assert.Equal(t, "{}", string(encoded))
}

func TestRenderImagesShouldRejectMissingOrUnsafeReferences(t *testing.T) {
	for name, body := range map[string]string{
		"missing": `{"images":{}}`, "null": `{"images":{"1:2":null}}`, "empty": `{"images":{"1:2":""}}`,
		"relative":       `{"images":{"1:2":"/private-signature.png"}}`,
		"insecure":       `{"images":{"1:2":"http://cdn.figma.com/private-signature.png"}}`,
		"user info":      `{"images":{"1:2":"https://private-signature@cdn.figma.com/one.png"}}`,
		"port":           `{"images":{"1:2":"https://cdn.figma.com:444/private-signature.png"}}`,
		"fragment":       `{"images":{"1:2":"https://cdn.figma.com/one.png#private-signature"}}`,
		"bad escape":     `{"images":{"1:2":"https://%private-signature/one.png"}}`,
		"provider error": `{"err":"private-signature","images":{}}`,
	} {
		t.Run(name, func(t *testing.T) {
			client := fakeClient(t, func(w http.ResponseWriter, _ *http.Request) { _, err := fmt.Fprint(w, body); assert.NoError(t, err) })
			images, err := client.RenderImages(context.Background(), []string{frameURL}, "version", 1)
			require.Error(t, err)
			assert.Nil(t, images)
			assert.NotContains(t, err.Error(), "private-signature")
			assert.Contains(t, err.Error(), "retry")
		})
	}
}

func TestRenderImagesShouldValidateSourcesAndScaleBeforeRequests(t *testing.T) {
	calls := 0
	client := fakeClient(t, func(w http.ResponseWriter, _ *http.Request) { calls++; w.WriteHeader(http.StatusInternalServerError) })
	for _, scale := range []float64{0, 0.009, 4.1, math.NaN(), math.Inf(1), math.Inf(-1)} {
		_, err := client.RenderImages(context.Background(), []string{frameURL}, "version", scale)
		require.Error(t, err)
	}
	_, err := client.RenderImages(context.Background(), nil, "version", 1)
	require.Error(t, err)
	_, err = client.RenderImages(context.Background(), []string{frameURL}, "", 1)
	require.Error(t, err)
	_, err = client.RenderImages(context.Background(), []string{frameURL, strings.Replace(frameURL, "ExampleKey", "AnotherKey", 1)}, "version", 1)
	require.Error(t, err)
	_, err = client.RenderImages(context.Background(), []string{"https://attacker.invalid/" + fixtureCredential}, "version", 1)
	require.Error(t, err)
	assert.Zero(t, calls)
}

func TestRenderImagesShouldPreserveRateLimitEvidenceWithoutRetrying(t *testing.T) {
	calls := 0
	client := fakeClient(t, func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.Header().Set("Retry-After", "23")
		w.WriteHeader(http.StatusTooManyRequests)
		_, err := fmt.Fprint(w, fixtureCredential)
		assert.NoError(t, err)
	})
	_, err := client.RenderImages(context.Background(), []string{frameURL}, "version", 1)
	require.Error(t, err)
	var failure *RequestError
	require.ErrorAs(t, err, &failure)
	assert.Equal(t, 23*time.Second, failure.RetryAfter)
	assert.NotContains(t, err.Error(), fixtureCredential)
	assert.Equal(t, 1, calls)
}

func TestRenderImagesAcceptsCanonicalGantryCitations(t *testing.T) {
	client := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "1:2,3:4", r.URL.Query().Get("ids"))
		assert.Equal(t, "pinned", r.URL.Query().Get("version"))
		_, err := fmt.Fprint(w, `{"images":{"1:2":"https://cdn.figma.com/one.png","3:4":"https://cdn.figma.com/two.png"}}`)
		assert.NoError(t, err)
	})
	images, err := client.RenderImages(context.Background(), []string{frameURL, "@figma:ExampleKey/1:2", "@figma:ExampleKey/3:4"}, "pinned", 2)
	require.NoError(t, err)
	assert.Len(t, images, 2)
}
