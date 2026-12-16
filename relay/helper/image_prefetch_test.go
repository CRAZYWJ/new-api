package helper

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const pngMagic = "\x89PNG\r\n\x1a\n"

func serveImage(t *testing.T, contentType string, body []byte) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if contentType != "" {
			w.Header().Set("Content-Type", contentType)
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func chatRequestWithImage(url any) *dto.GeneralOpenAIRequest {
	return &dto.GeneralOpenAIRequest{
		Model: "gpt-5.6-luna",
		Messages: []dto.Message{{
			Role: "user",
			Content: []any{
				map[string]any{"type": "text", "text": "看图"},
				map[string]any{"type": "image_url", "image_url": url},
			},
		}},
	}
}

func TestPrefetchInternalImagesForChat(t *testing.T) {
	pngBody := []byte(pngMagic + "rest-of-image")
	srv := serveImage(t, "image/png", pngBody)
	t.Cleanup(func() {
		common.ImagePrefetchEnabled = true
		common.ImagePrefetchHostSuffixes = "aac.tech"
		common.ImagePrefetchInternalChannelPrefixes = "AAC"
	})

	t.Run("replaces allowlisted host with data url", func(t *testing.T) {
		common.ImagePrefetchHostSuffixes = "127.0.0.1"
		internalURL := srv.URL + "/pic.png"
		req := chatRequestWithImage(map[string]any{"url": internalURL, "detail": "high"})
		info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelName: "azure-gpt-5.6-luna"}}

		require.NoError(t, PrefetchInternalImagesForChat(info, req))

		part := req.Messages[0].Content.([]any)[1].(map[string]any)
		img := part["image_url"].(map[string]any)
		decoded, err := base64.StdEncoding.DecodeString(strings.SplitN(img["url"].(string), ";base64,", 2)[1])
		require.NoError(t, err)
		assert.Equal(t, pngBody, decoded)
		assert.Equal(t, "high", img["detail"])
		// data URL 前缀指向 sniff/header 得到的类型
		assert.True(t, strings.HasPrefix(img["url"].(string), "data:image/png;base64,"))
	})

	t.Run("replaces plain string image_url form", func(t *testing.T) {
		common.ImagePrefetchHostSuffixes = "127.0.0.1"
		internalURL := srv.URL + "/pic.png"
		req := chatRequestWithImage(internalURL)
		info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelName: "azure-gpt-5.6-luna"}}

		require.NoError(t, PrefetchInternalImagesForChat(info, req))

		part := req.Messages[0].Content.([]any)[1].(map[string]any)
		img := part["image_url"].(map[string]any)
		assert.True(t, strings.HasPrefix(img["url"].(string), "data:image/png;base64,"))
	})

	t.Run("skips internal channel by name prefix", func(t *testing.T) {
		common.ImagePrefetchHostSuffixes = "aac.tech"
		internalURL := srv.URL + "/pic.png"
		req := chatRequestWithImage(map[string]any{"url": internalURL})
		info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelName: "AAC-deepseek-v4.1-flash-czgw-h200-1a"}}

		require.NoError(t, PrefetchInternalImagesForChat(info, req))

		part := req.Messages[0].Content.([]any)[1].(map[string]any)
		assert.Equal(t, internalURL, part["image_url"].(map[string]any)["url"])
	})

	t.Run("passes through host outside allowlist", func(t *testing.T) {
		common.ImagePrefetchHostSuffixes = "aac.tech"
		publicURL := srv.URL + "/pic.png"
		req := chatRequestWithImage(map[string]any{"url": publicURL})
		info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelName: "azure-gpt-5.6-luna"}}

		require.NoError(t, PrefetchInternalImagesForChat(info, req))

		part := req.Messages[0].Content.([]any)[1].(map[string]any)
		assert.Equal(t, publicURL, part["image_url"].(map[string]any)["url"])
	})

	t.Run("rejects oversized image", func(t *testing.T) {
		common.ImagePrefetchHostSuffixes = "127.0.0.1"
		common.ImagePrefetchMaxImageMB = 1
		big := make([]byte, 1<<20+1)
		internalURL := serveImage(t, "image/png", big).URL + "/big.png"
		req := chatRequestWithImage(map[string]any{"url": internalURL})
		info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelName: "azure-gpt-5.6-luna"}}

		err := PrefetchInternalImagesForChat(info, req)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "prefetch limit")
	})

	t.Run("disabled option is a no-op", func(t *testing.T) {
		common.ImagePrefetchEnabled = false
		internalURL := srv.URL + "/pic.png"
		req := chatRequestWithImage(map[string]any{"url": internalURL})
		info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelName: "azure-gpt-5.6-luna"}}

		require.NoError(t, PrefetchInternalImagesForChat(info, req))

		part := req.Messages[0].Content.([]any)[1].(map[string]any)
		assert.Equal(t, internalURL, part["image_url"].(map[string]any)["url"])
	})

	t.Run("data urls and non-images are untouched", func(t *testing.T) {
		common.ImagePrefetchHostSuffixes = "aac.tech"
		dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte(pngMagic))
		req := &dto.GeneralOpenAIRequest{
			Model: "gpt-5.6-luna",
			Messages: []dto.Message{{
				Role: "user",
				Content: []any{
					map[string]any{"type": "text", "text": "hi"},
					map[string]any{"type": "image_url", "image_url": map[string]any{"url": dataURL}},
				},
			}},
		}
		info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelName: "azure-gpt-5.6-luna"}}

		require.NoError(t, PrefetchInternalImagesForChat(info, req))

		part := req.Messages[0].Content.([]any)[1].(map[string]any)
		assert.Equal(t, dataURL, part["image_url"].(map[string]any)["url"])
	})
}

func TestPrefetchInternalImagesForResponses(t *testing.T) {
	srv := serveImage(t, "image/png", []byte(pngMagic+"body"))
	t.Cleanup(func() {
		common.ImagePrefetchHostSuffixes = "aac.tech"
		common.ImagePrefetchInternalChannelPrefixes = "AAC"
	})

	t.Run("replaces input_image urls", func(t *testing.T) {
		common.ImagePrefetchHostSuffixes = "127.0.0.1"
		internalURL := srv.URL + "/pic.png"
		req := &dto.OpenAIResponsesRequest{
			Model: "gpt-5.6-luna",
			Input: mustJSON(t, []any{map[string]any{
				"type": "message",
				"role": "user",
				"content": []any{
					map[string]any{"type": "input_text", "text": "看图"},
					map[string]any{"type": "input_image", "image_url": internalURL, "detail": "high"},
				},
			}}),
		}
		info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelName: "azure-gpt-5.6-luna"}}

		require.NoError(t, PrefetchInternalImagesForResponses(info, req))

		var items []map[string]any
		require.NoError(t, common.Unmarshal(req.Input, &items))
		content := items[0]["content"].([]any)
		img := content[1].(map[string]any)
		assert.True(t, strings.HasPrefix(img["image_url"].(string), "data:image/png;base64,"))
		assert.Equal(t, "high", img["detail"])
	})

	t.Run("skips internal channel", func(t *testing.T) {
		common.ImagePrefetchHostSuffixes = "aac.tech"
		internalURL := srv.URL + "/pic.png"
		req := &dto.OpenAIResponsesRequest{
			Model: "deepseek-v4.1-flash",
			Input: mustJSON(t, []any{map[string]any{
				"type":    "message",
				"role":    "user",
				"content": []any{map[string]any{"type": "input_image", "image_url": internalURL}},
			}}),
		}
		info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelName: "AAC-deepseek-v4.1-flash-sg-h20-2"}}

		require.NoError(t, PrefetchInternalImagesForResponses(info, req))

		var items []map[string]any
		require.NoError(t, common.Unmarshal(req.Input, &items))
		content := items[0]["content"].([]any)
		assert.Equal(t, internalURL, content[0].(map[string]any)["image_url"])
	})
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	data, err := common.Marshal(v)
	require.NoError(t, err)
	return data
}
