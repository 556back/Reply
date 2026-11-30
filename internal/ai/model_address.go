package ai

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	ChatCompletionsPath = "/chat/completions"
	EmbeddingsPath      = "/embeddings"
)

func ParseModelAddress(address string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return nil, fmt.Errorf("invalid model API address")
	}
	return u, nil
}

// CompatibleAPIBaseURL accepts a base URL or a complete conventional endpoint.
// The SDK appends operationPath itself, so remove that exact path only when present.
func CompatibleAPIBaseURL(address, operationPath string) (baseURL, query string, err error) {
	u, err := ParseModelAddress(address)
	if err != nil {
		return "", "", err
	}
	u.Path = strings.TrimSuffix(strings.TrimRight(u.Path, "/"), operationPath) + "/"
	u.RawPath = ""
	query, u.RawQuery = u.RawQuery, ""
	u.ForceQuery = false
	return u.String(), query, nil
}

// CompatibleAPIHTTPClient preserves gateway query parameters when the SDK
// resolves its operation path relative to the base URL.
func CompatibleAPIHTTPClient(query string, timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:   timeout,
		Transport: modelQueryTransport(query),
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

type modelQueryTransport string

func (query modelQueryTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	request := req.Clone(req.Context())
	if request.URL.RawQuery == "" {
		request.URL.RawQuery = string(query)
	} else {
		request.URL.RawQuery += "&" + string(query)
	}
	return http.DefaultTransport.RoundTrip(request)
}
