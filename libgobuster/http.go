package libgobuster

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

const defaultMaxResponseBodySize int64 = 10 * 1024 * 1024

// HTTPHeader holds a single key value pair of a HTTP header
type HTTPHeader struct {
	Name  string
	Value string
}

// HTTPClient represents a http object
type HTTPClient struct {
	client                *http.Client
	userAgent             string
	defaultUserAgent      string
	username              string
	password              string
	headers               []HTTPHeader
	noCanonicalizeHeaders bool
	cookies               string
	method                string
	host                  string
	logger                *Logger
	maxResponseBodySize   int64
	rateLimit             *rateLimitGate
	maxTries              int
}

// RequestOptions is used to pass options to a single individual request
type RequestOptions struct {
	Host       string
	Body       io.Reader
	ReturnBody bool
	// AllowPartialBody returns the part of the body that was received if it is
	// too big or can't be read completely, instead of returning an error. Only
	// relevant if ReturnBody is set.
	AllowPartialBody         bool
	ModifiedHeaders          []HTTPHeader
	UpdatedBasicAuthUsername string
	UpdatedBasicAuthPassword string
	// Progress is used to report messages like rate limit pauses to the user. If nil the
	// messages are written to the logger instead.
	Progress *Progress
}

// NewHTTPClient returns a new HTTPClient
func NewHTTPClient(opt *HTTPOptions, logger *Logger) (*HTTPClient, error) {
	var proxyURLFunc func(*http.Request) (*url.URL, error)
	var client HTTPClient
	proxyURLFunc = http.ProxyFromEnvironment

	if opt == nil {
		return nil, errors.New("options is nil")
	}

	if opt.Proxy != "" {
		proxyURL, err := url.Parse(opt.Proxy)
		if err != nil {
			return nil, fmt.Errorf("proxy URL is invalid (%w)", err)
		}
		proxyURLFunc = http.ProxyURL(proxyURL)
	}

	var redirectFunc func(req *http.Request, via []*http.Request) error
	if !opt.FollowRedirect {
		redirectFunc = func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		}
	} else {
		redirectFunc = nil
	}

	tlsConfig := tls.Config{
		InsecureSkipVerify: opt.NoTLSValidation, // nolint:gosec
		// enable TLS1.0 and TLS1.1 support
		MinVersion: tls.VersionTLS10,
	}
	if opt.TLSCertificate != nil {
		tlsConfig.Certificates = []tls.Certificate{*opt.TLSCertificate}
	}
	if opt.TLSRenegotiation {
		tlsConfig.Renegotiation = tls.RenegotiateOnceAsClient
	}

	transport := &http.Transport{
		Proxy:               proxyURLFunc,
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 100,
		TLSClientConfig:     &tlsConfig,
	}

	// set specific network interface
	if opt.LocalAddr != nil {
		logger.Debugf("Setting local address to %s", opt.LocalAddr.String())
		dialer := &net.Dialer{
			Timeout:   opt.Timeout,
			LocalAddr: opt.LocalAddr,
		}
		transport.DialContext = dialer.DialContext
	}

	client.client = &http.Client{
		Timeout:       opt.Timeout,
		CheckRedirect: redirectFunc,
		Transport:     transport,
	}

	client.username = opt.Username
	client.password = opt.Password
	client.userAgent = opt.UserAgent
	client.defaultUserAgent = DefaultUserAgent()
	client.headers = opt.Headers
	client.noCanonicalizeHeaders = opt.NoCanonicalizeHeaders
	client.cookies = opt.Cookies
	client.method = opt.Method
	if client.method == "" {
		client.method = http.MethodGet
	}
	// Host header needs to be set separately
	for _, h := range opt.Headers {
		if http.CanonicalHeaderKey(h.Name) == "Host" {
			client.host = h.Value
			break
		}
	}
	client.logger = logger
	client.maxResponseBodySize = defaultMaxResponseBodySize
	client.maxTries = 1
	if opt.RetryOnTimeout && opt.RetryAttempts > 0 {
		// add it so it will be the overall max requests
		client.maxTries += opt.RetryAttempts
	}
	if opt.RateLimitSleep > 0 {
		client.rateLimit = newRateLimitGate(opt.RateLimitSleep)
	}
	return &client, nil
}

// Request makes a http request and returns the status, the content length, the headers, the body and an error
// if you want the body returned set the corresponding property inside RequestOptions.
// If a rate limit sleep is configured, 429 responses pause all requests made with this client
// and the request is retried once the rate limit is gone.
func (client *HTTPClient) Request(ctx context.Context, fullURL url.URL, opts RequestOptions) (int, int64, http.Header, []byte, error) {
	if client.rateLimit == nil {
		return client.request(ctx, fullURL, opts)
	}
	return client.requestWithRateLimit(ctx, fullURL, opts)
}

// RequestWithRetry behaves like Request but sends the request again on timeouts if
// retries are configured. Common errors are converted to user friendly ones.
func (client *HTTPClient) RequestWithRetry(ctx context.Context, fullURL url.URL, opts RequestOptions) (int, int64, http.Header, []byte, error) {
	// the body needs to be sent again on every retry so buffer it
	var reqBody []byte
	if opts.Body != nil {
		var err error
		reqBody, err = io.ReadAll(opts.Body)
		if err != nil {
			return 0, 0, nil, nil, fmt.Errorf("could not read request body: %w", err)
		}
	}

	for try := 1; ; try++ {
		if opts.Body != nil {
			opts.Body = bytes.NewReader(reqBody)
		}

		statusCode, length, header, body, err := client.Request(ctx, fullURL, opts)
		if err == nil {
			return statusCode, length, header, body, nil
		}
		if !isTimeout(err) || try >= client.maxTries {
			return 0, 0, nil, nil, friendlyRequestError(err)
		}
	}
}

func (client *HTTPClient) requestWithRateLimit(ctx context.Context, fullURL url.URL, opts RequestOptions) (int, int64, http.Header, []byte, error) {
	gate := client.rateLimit

	// the body needs to be sent again on every retry so buffer it
	var reqBody []byte
	if opts.Body != nil {
		var err error
		reqBody, err = io.ReadAll(opts.Body)
		if err != nil {
			return 0, 0, nil, nil, fmt.Errorf("could not read request body: %w", err)
		}
	}

	leader := false
	defer func() {
		if leader {
			gate.resume()
		}
	}()

	var gen uint64
	for attempt := 1; ; attempt++ {
		if !leader {
			var err error
			gen, err = gate.wait(ctx)
			if err != nil {
				// context canceled while waiting
				return 0, 0, nil, nil, nil
			}
		}

		if opts.Body != nil {
			opts.Body = bytes.NewReader(reqBody)
		}

		statusCode, length, header, body, err := client.request(ctx, fullURL, opts)
		if err != nil || statusCode != http.StatusTooManyRequests {
			if leader && err == nil {
				client.message(opts.Progress, LevelInfo, fmt.Sprintf("rate limit is gone (status %d on %s), resuming requests", statusCode, fullURL.String()))
			}
			// the deferred resume releases all other workers if we are the leader
			return statusCode, length, header, body, err
		}

		if !leader {
			leader = gate.tryPause(gen)
			if !leader {
				// another worker is handling the pause (or already did), wait and retry
				continue
			}
		}

		client.message(opts.Progress, LevelWarn, fmt.Sprintf("received status %d on %s (attempt %d), pausing all requests for %s", statusCode, fullURL.String(), attempt, gate.sleep))
		if err := gate.sleepFor(ctx); err != nil {
			return 0, 0, nil, nil, nil
		}
	}
}

func (client *HTTPClient) message(progress *Progress, level MessageLevel, msg string) {
	if progress != nil {
		progress.MessageChan <- Message{Level: level, Message: msg}
		return
	}
	if level == LevelWarn {
		client.logger.Warn(msg)
	} else {
		client.logger.Info(msg)
	}
}

func (client *HTTPClient) request(ctx context.Context, fullURL url.URL, opts RequestOptions) (int, int64, http.Header, []byte, error) {
	resp, err := client.makeRequest(ctx, fullURL, opts)
	if err != nil {
		// ignore context canceled errors
		if errors.Is(ctx.Err(), context.Canceled) {
			return 0, 0, nil, nil, nil
		}
		return 0, 0, nil, nil, err
	}
	defer resp.Body.Close()

	var body []byte
	var length int64
	if opts.ReturnBody {
		body, length, err = client.readBody(resp, fullURL, opts)
	} else {
		length = client.discardBody(ctx, resp, fullURL, opts)
	}
	// the run was stopped while reading the body
	if errors.Is(ctx.Err(), context.Canceled) {
		return 0, 0, nil, nil, nil
	}
	if err != nil {
		return 0, 0, nil, nil, err
	}

	return resp.StatusCode, length, resp.Header, body, nil
}

// readBody returns the body and the length of the response
func (client *HTTPClient) readBody(resp *http.Response, fullURL url.URL, opts RequestOptions) ([]byte, int64, error) {
	body, err := io.ReadAll(io.LimitReader(resp.Body, client.maxResponseBodySize+1))
	tooBig := int64(len(body)) > client.maxResponseBodySize
	if err == nil && !tooBig {
		return body, int64(len(body)), nil
	}

	if !opts.AllowPartialBody {
		if err != nil {
			return nil, 0, fmt.Errorf("could not read body %w", err)
		}
		return nil, 0, fmt.Errorf("response body exceeds maximum size of %d bytes", client.maxResponseBodySize)
	}

	if tooBig {
		body = body[:client.maxResponseBodySize]
	}
	client.message(opts.Progress, LevelWarn, fmt.Sprintf("could not read the whole response body of %s, only using the first %d bytes", fullURL.String(), len(body)))
	// prefer the length sent by the server as we did not read everything
	return body, max(resp.ContentLength, int64(len(body))), nil
}

// discardBody reads the body without storing it and returns the length of the response.
// The status code is already known, so problems with reading the body are not
// treated as an error. Otherwise big files would be reported as timeouts.
func (client *HTTPClient) discardBody(ctx context.Context, resp *http.Response, fullURL url.URL, opts RequestOptions) int64 {
	// no need to download big files if we already know the length. HEAD responses contain a
	// length but have no body.
	if resp.Request.Method != http.MethodHead && resp.ContentLength > client.maxResponseBodySize {
		return resp.ContentLength
	}

	// DO NOT REMOVE!
	// absolutely needed so golang will reuse connections!
	length, err := io.Copy(io.Discard, resp.Body)
	if err == nil {
		return length
	}
	if resp.ContentLength >= 0 {
		return resp.ContentLength
	}
	if ctx.Err() == nil {
		client.message(opts.Progress, LevelWarn, fmt.Sprintf("could not read the whole response body of %s, the size is only the %d bytes received", fullURL.String(), length))
	}
	return length
}

func (client *HTTPClient) makeRequest(ctx context.Context, fullURL url.URL, opts RequestOptions) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, client.method, fullURL.String(), opts.Body)
	if err != nil {
		return nil, err
	}

	if client.cookies != "" {
		req.Header.Set("Cookie", client.cookies)
	}

	// Use host for VHOST mode on a per-request basis, otherwise the one provided from headers
	if opts.Host != "" {
		req.Host = opts.Host
	} else if client.host != "" {
		req.Host = client.host
	}

	if client.userAgent != "" {
		req.Header.Set("User-Agent", client.userAgent)
	} else {
		req.Header.Set("User-Agent", client.defaultUserAgent)
	}

	// add custom headers
	// if ModifiedHeaders are supplied use those, otherwise use the original ones
	// currently only relevant on fuzzing
	if len(opts.ModifiedHeaders) > 0 {
		for _, h := range opts.ModifiedHeaders {
			// empty headers are not valid (happens when fuzzing the host header for example because the slice is initialized with the provided header length)
			if h.Name == "" {
				continue
			}

			if client.noCanonicalizeHeaders {
				// https://stackoverflow.com/questions/26351716/how-to-keep-key-case-sensitive-in-request-header-using-golang
				req.Header[h.Name] = []string{h.Value}
			} else {
				req.Header.Set(h.Name, h.Value)
			}
		}
	} else {
		for _, h := range client.headers {
			// the Host header is already set via req.Host
			if http.CanonicalHeaderKey(h.Name) == "Host" {
				continue
			}

			if client.noCanonicalizeHeaders {
				// https://stackoverflow.com/questions/26351716/how-to-keep-key-case-sensitive-in-request-header-using-golang
				req.Header[h.Name] = []string{h.Value}
			} else {
				req.Header.Set(h.Name, h.Value)
			}
		}
	}

	if opts.UpdatedBasicAuthUsername != "" {
		req.SetBasicAuth(opts.UpdatedBasicAuthUsername, opts.UpdatedBasicAuthPassword)
	} else if client.username != "" {
		req.SetBasicAuth(client.username, client.password)
	}

	if client.logger.debug {
		dump, err := httputil.DumpRequestOut(req, false)
		if err != nil {
			return nil, err
		}
		client.logger.Debugf("%s", dump)
	}

	resp, err := client.client.Do(req) // nolint:gosec
	if err != nil {
		if ue, ok := errors.AsType[*url.Error](err); ok {
			if strings.HasPrefix(ue.Err.Error(), "x509") {
				return nil, fmt.Errorf("invalid certificate: %w", ue.Err)
			}
		}
		return nil, err
	}

	return resp, nil
}
