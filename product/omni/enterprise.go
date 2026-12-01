package omni

import (
	"crypto/rand"
	"errors"
	"net"
	"net/http"
	"strconv"
	"time"
)

// Authentication lives only for the lifetime of this desktop process.
var enterpriseToken = rand.Text() + rand.Text()

type enterpriseTransport struct{ local http.RoundTripper }

func (t enterpriseTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	host, port, err := net.SplitHostPort(r.URL.Host)
	p, parseErr := strconv.Atoi(port)
	if err != nil || parseErr != nil || p < 1 || p > 65535 || host != "127.0.0.1" ||
		r.URL.Scheme != "http" || r.URL.User != nil || r.URL.Path != "/v1/audio/transcriptions" ||
		r.URL.RawQuery != "" || r.Method != http.MethodPost {
		return nil, errors.New("transcription requires the local ASR process")
	}
	req := r.Clone(r.Context())
	req.Header.Set("Authorization", "Bearer "+enterpriseToken)
	return t.local.RoundTrip(req)
}

func enterpriseClient() *http.Client {
	return &http.Client{
		Transport:     enterpriseTransport{&http.Transport{Proxy: nil, MaxIdleConnsPerHost: 4, IdleConnTimeout: 30 * time.Second}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
