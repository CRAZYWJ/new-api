package helper

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
)

// PrefetchInternalImagesForChat rewrites whitelisted intranet image URLs in an
// OpenAI chat request into data URLs. External providers cannot reach intranet
// hosts, so the gateway fetches the image on their behalf. Requests routed to
// internal channels (name matching ImagePrefetchInternalChannelPrefixes) are
// skipped: their inference services fetch intranet URLs themselves.
func PrefetchInternalImagesForChat(info *relaycommon.RelayInfo, request *dto.GeneralOpenAIRequest) error {
	replacer, err := internalImageReplacer(info)
	if err != nil {
		return err
	}
	if replacer == nil {
		return nil
	}
	if err := request.ReplaceRemoteImageURLs(replacer); err != nil {
		return types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithStatusCode(http.StatusBadRequest))
	}
	return nil
}

// PrefetchInternalImagesForResponses is the Responses API counterpart of
// PrefetchInternalImagesForChat.
func PrefetchInternalImagesForResponses(info *relaycommon.RelayInfo, request *dto.OpenAIResponsesRequest) error {
	replacer, err := internalImageReplacer(info)
	if err != nil {
		return err
	}
	if replacer == nil {
		return nil
	}
	if err := request.ReplaceRemoteImageURLs(replacer); err != nil {
		return types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithStatusCode(http.StatusBadRequest))
	}
	return nil
}

// internalImageReplacer returns the URL replacement callback, or nil when the
// feature is disabled, the channel is internal, or no allowlist is configured.
func internalImageReplacer(info *relaycommon.RelayInfo) (func(u string) (string, error), error) {
	if !common.ImagePrefetchEnabled || info == nil || info.ChannelMeta == nil {
		return nil, nil
	}
	channelName := strings.ToLower(info.ChannelMeta.ChannelName)
	for prefix := range strings.SplitSeq(strings.ToLower(common.ImagePrefetchInternalChannelPrefixes), ",") {
		if p := strings.TrimSpace(prefix); p != "" && strings.HasPrefix(channelName, p) {
			return nil, nil
		}
	}
	var suffixes []string
	for suffix := range strings.SplitSeq(strings.ToLower(common.ImagePrefetchHostSuffixes), ",") {
		if s := strings.TrimSpace(suffix); s != "" {
			suffixes = append(suffixes, s)
		}
	}
	if len(suffixes) == 0 {
		return nil, nil
	}
	hostAllowed := func(host string) bool {
		host = strings.ToLower(strings.TrimSuffix(host, "."))
		for _, s := range suffixes {
			if host == s || strings.HasSuffix(host, "."+s) {
				return true
			}
		}
		return false
	}
	maxBytes := int64(common.ImagePrefetchMaxImageMB) << 20
	timeout := time.Duration(common.ImagePrefetchTimeoutSeconds) * time.Second
	return func(u string) (string, error) {
		// Only prefetch hosts on the allowlist. Public image URLs are left
		// untouched so the upstream model can fetch them itself; the gateway
		// only solves the case where external models cannot reach intranet hosts.
		parsed, err := url.Parse(u)
		if err != nil || !hostAllowed(parsed.Hostname()) {
			return u, nil
		}
		dataURL, err := fetchImageAsDataURL(u, hostAllowed, maxBytes, timeout)
		if err != nil {
			common.SysError(fmt.Sprintf("image prefetch failed for %s: %s", u, err.Error()))
			return "", fmt.Errorf("internal image prefetch failed for %s: %w", u, err)
		}
		return dataURL, nil
	}, nil
}

func fetchImageAsDataURL(rawURL string, hostAllowed func(string) bool, maxBytes int64, timeout time.Duration) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("invalid image url: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("unsupported image url scheme %q", u.Scheme)
	}
	if !hostAllowed(u.Hostname()) {
		return "", fmt.Errorf("image host %q is not in the prefetch allowlist", u.Hostname())
	}
	client := &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if !hostAllowed(req.URL.Hostname()) {
				return fmt.Errorf("redirect host %q is not in the prefetch allowlist", req.URL.Hostname())
			}
			return nil
		},
	}
	resp, err := client.Get(rawURL)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("image fetch returned http %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return "", err
	}
	if int64(len(data)) > maxBytes {
		return "", fmt.Errorf("image exceeds the %d MB prefetch limit", maxBytes>>20)
	}
	contentType := resp.Header.Get("Content-Type")
	if i := strings.Index(contentType, ";"); i >= 0 {
		contentType = contentType[:i]
	}
	contentType = strings.ToLower(strings.TrimSpace(contentType))
	if !strings.HasPrefix(contentType, "image/") {
		contentType = http.DetectContentType(data)
	}
	if !strings.HasPrefix(contentType, "image/") {
		return "", fmt.Errorf("content-type %q is not an image", contentType)
	}
	return "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}
