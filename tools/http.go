package tools

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxShortErrRunes = 64

func NewHTTPClient(timeout time.Duration) *http.Client {
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   10,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		ForceAttemptHTTP2:     true,
	}

	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}
}

func isRetryableStatus(statusCode int) bool {
	return statusCode == http.StatusTooManyRequests || statusCode >= http.StatusInternalServerError
}

func DoWithRetry(client *http.Client, reqFn func() (*http.Request, error), attempts int, baseDelay time.Duration) (*http.Response, error) {
	if attempts < 1 {
		attempts = 1
	}

	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		req, err := reqFn()
		if err != nil {
			return nil, err
		}

		resp, err := client.Do(req)
		if err == nil && !isRetryableStatus(resp.StatusCode) {
			return resp, nil
		}

		if resp != nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if err == nil {
				err = errors.New("server returned " + resp.Status)
			}
		}
		lastErr = err

		if attempt < attempts-1 && baseDelay > 0 {
			time.Sleep(baseDelay * time.Duration(attempt+1))
		}
	}

	return nil, lastErr
}

func GetWithRetry(client *http.Client, rawURL string, attempts int, baseDelay time.Duration) (*http.Response, error) {
	return DoWithRetry(client, func() (*http.Request, error) {
		return http.NewRequest(http.MethodGet, rawURL, nil)
	}, attempts, baseDelay)
}

func FormatShortError(err error) string {
	if err == nil {
		return ""
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Err != nil {
		err = urlErr.Err
	}
	msg := strings.Join(strings.Fields(err.Error()), " ")
	runes := []rune(msg)
	if len(runes) > maxShortErrRunes {
		return string(runes[:maxShortErrRunes-3]) + "..."
	}
	return msg
}
