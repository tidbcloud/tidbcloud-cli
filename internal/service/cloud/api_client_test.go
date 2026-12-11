// Copyright 2026 PingCAP, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package cloud

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/icholy/digest"
	"github.com/stretchr/testify/require"
	"github.com/tidbcloud/tidbcloud-cli/internal/redact"
)

type trackingReadCloser struct {
	io.Reader
	closed bool
}

func (r *trackingReadCloser) Close() error {
	r.closed = true
	return nil
}

func redirectTestClient(t *testing.T, auth string, inner http.RoundTripper) *http.Client {
	t.Helper()
	var rt http.RoundTripper
	if auth == "bearer" {
		rt = NewTransportWithBearToken(inner, "test-token")
	} else {
		dt := NewDigestTransport("test-public-key", "test-private-key").(*digest.Transport)
		dt.Transport = inner
		rt = dt
	}
	branch, _, _, _, _, iam, _, _, _, _, err := NewApiClient(rt, DefaultServerlessEndpoint, DefaultIAMEndpoint)
	require.NoError(t, err)
	require.Same(t, branch.GetConfig().HTTPClient, iam.GetConfig().HTTPClient)
	return branch.GetConfig().HTTPClient
}

func testHTTPResponse(r *http.Request, status int, header http.Header) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     header,
		Body:       http.NoBody,
		Request:    r,
	}
}

func TestDebugTransportUsesSharedRedaction(t *testing.T) {
	t.Setenv("TICLOUD_DEBUG", "true")
	transport, ok := NewDebugTransport(http.DefaultTransport).(*redact.DebugTransport)
	require.True(t, ok)
	require.True(t, transport.Debug)
	const body = `{"rootPassword":"super-secret"}`
	request, err := http.NewRequest(http.MethodPost, "https://example.com/v1beta2/tidbs/123:resetRootPassword", strings.NewReader(body))
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer secret")
	dump := redact.DumpRequest(request)
	require.NotContains(t, dump, "super-secret")
	require.NotContains(t, dump, "Bearer secret")
	require.Equal(t, "Bearer secret", request.Header.Get("Authorization"))
	payload, err := io.ReadAll(request.Body)
	require.NoError(t, err)
	require.JSONEq(t, body, string(payload))
}

func TestParseNextGenErrorOmitsHTMLResponseBody(t *testing.T) {
	request, err := http.NewRequest(http.MethodGet, "https://example.com/v1beta2/regions", nil)
	require.NoError(t, err)
	body := "<!doctype html><html><body>sensitive-noise</body></html>"
	responseBody := &trackingReadCloser{Reader: strings.NewReader(body)}
	response := &http.Response{
		Header:  http.Header{"Content-Type": []string{"text/html; charset=utf-8"}},
		Body:    responseBody,
		Request: request,
	}

	parsed := parseNextGenError(fmt.Errorf("undefined response type"), response)
	require.Contains(t, parsed.Error(), "[GET /v1beta2/regions]")
	require.Contains(t, parsed.Error(), "body omitted")
	require.NotContains(t, parsed.Error(), "sensitive-noise")
	require.True(t, responseBody.closed)
}

func TestAPIRedirectRejectsOtherOrigins(t *testing.T) {
	for _, auth := range []string{"bearer", "digest"} {
		for _, origin := range []string{DefaultServerlessEndpoint, DefaultIAMEndpoint} {
			for _, target := range []string{
				"https://attacker.example/target",
				origin + ".attacker.example/target",
				origin + ":8443/target",
				strings.Replace(origin, "https:", "http:", 1) + "/target",
			} {
				for _, status := range []int{301, 302, 303, 307, 308} {
					t.Run(auth+"/"+origin+"/"+target+"/"+strconv.Itoa(status), func(t *testing.T) {
						var targetRequests, targetCredentials int
						client := redirectTestClient(t, auth, roundTripFunc(func(r *http.Request) (*http.Response, error) {
							if r.URL.String() == origin+"/start" {
								return testHTTPResponse(r, status, http.Header{"Location": {"/middle"}}), nil
							}
							if r.URL.String() == origin+"/middle" {
								return testHTTPResponse(r, status, http.Header{"Location": {target}}), nil
							}
							targetRequests++
							if r.Header.Get("Authorization") != "" {
								targetCredentials++
								return testHTTPResponse(r, http.StatusOK, nil), nil
							}
							// A malicious target can issue its own Digest challenge.
							return testHTTPResponse(r, http.StatusUnauthorized, http.Header{
								"Www-Authenticate": {`Digest realm="attacker", nonce="test-nonce", qop="auth", algorithm=MD5`},
							}), nil
						}))
						resp, err := client.Get(origin + "/start")
						if resp != nil {
							resp.Body.Close()
						}
						require.Zero(t, targetCredentials, "redirect target received credentials")
						require.Zero(t, targetRequests, "redirect target received a request")
						require.ErrorContains(t, err, "API redirect must remain on the same HTTPS origin")
					})
				}
			}
		}
	}
}

func TestAPIRedirectAllowsSameOrigin(t *testing.T) {
	for _, auth := range []string{"bearer", "digest"} {
		for _, target := range []string{"/target", "https://SERVERLESS.tidbapi.com:443/target"} {
			t.Run(auth+"/"+target, func(t *testing.T) {
				var authorizedPaths []string
				client := redirectTestClient(t, auth, roundTripFunc(func(r *http.Request) (*http.Response, error) {
					if auth == "digest" && r.Header.Get("Authorization") == "" {
						return testHTTPResponse(r, http.StatusUnauthorized, http.Header{
							"Www-Authenticate": {`Digest realm="api", nonce="test-nonce", qop="auth", algorithm=MD5`},
						}), nil
					}
					require.NotEmpty(t, r.Header.Get("Authorization"))
					authorizedPaths = append(authorizedPaths, r.URL.Path)
					if r.URL.Path == "/start" {
						return testHTTPResponse(r, http.StatusTemporaryRedirect, http.Header{"Location": {target}}), nil
					}
					return testHTTPResponse(r, http.StatusOK, nil), nil
				}))
				resp, err := client.Get(DefaultServerlessEndpoint + "/start")
				require.NoError(t, err)
				defer resp.Body.Close()
				require.Equal(t, http.StatusOK, resp.StatusCode)
				require.Equal(t, []string{"/start", "/target"}, authorizedPaths)
			})
		}
	}
}

func TestAPIRedirectLimit(t *testing.T) {
	requests := 0
	client := redirectTestClient(t, "bearer", roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests++
		return testHTTPResponse(r, http.StatusFound, http.Header{"Location": {"/loop"}}), nil
	}))
	resp, err := client.Get(DefaultServerlessEndpoint + "/loop")
	if resp != nil {
		resp.Body.Close()
	}
	require.ErrorContains(t, err, "stopped after 10 redirects")
	require.Equal(t, 10, requests)
}

func TestAPIErrorOmitsResponseDetails(t *testing.T) {
	for name, body := range map[string]string{
		"sensitive fields": `{"password":"body-secret","nested":{"access_token":"token-secret"}}`,
		"free text":        `{"message":"invalid rootPassword: body-secret"}`,
		"nested free text": `{"details":[{"reason":"privateKey: body-secret"}]}`,
		"signed URL":       `{"url":"https://example.com?X-Amz-Signature=url-secret"}`,
		"HTML":             "<html>body-secret</html>",
		"invalid JSON":     `{"privateKey":"body-secret`,
	} {
		for _, status := range []int{http.StatusBadRequest, http.StatusOK} {
			t.Run(name+"/"+strconv.Itoa(status), func(t *testing.T) {
				request, err := http.NewRequest(http.MethodPost, "https://api.example/v1beta1/projects?token=query-secret", nil)
				require.NoError(t, err)
				resp := &http.Response{
					StatusCode: status,
					Status:     strconv.Itoa(status) + " body-secret",
					Header:     http.Header{"X-Debug-Trace-Id": []string{"trace-123"}},
					Body:       io.NopCloser(strings.NewReader(body)),
					Request:    request,
				}
				err = parseError(errors.New("SDK may duplicate body-secret"), resp)
				require.EqualError(t, err, "[POST /v1beta1/projects]["+strconv.Itoa(status)+" "+http.StatusText(status)+"][trace-123]")
			})
		}
	}
}

type apiErrorTestBody struct {
	remaining int
	read      int
	closed    bool
	readError error
}

func (b *apiErrorTestBody) Read(p []byte) (int, error) {
	if b.readError != nil {
		return 0, b.readError
	}
	n := min(len(p), b.remaining)
	b.remaining -= n
	b.read += n
	if n == 0 {
		return 0, io.EOF
	}
	clear(p[:n])
	return n, nil
}

func (b *apiErrorTestBody) Close() error {
	b.closed = true
	return nil
}

func TestAPIErrorDoesNotReadResponseBody(t *testing.T) {
	for name, body := range map[string]*apiErrorTestBody{
		"large body": {remaining: 1 << 20},
		"read error": {readError: errors.New("read failure with body-secret")},
	} {
		t.Run(name, func(t *testing.T) {
			err := parseError(errors.New("SDK may duplicate body-secret"), &http.Response{
				StatusCode: http.StatusBadRequest,
				Body:       body,
			})
			require.EqualError(t, err, "[<method> <path>][400 Bad Request][<request_id>]")
			require.Zero(t, body.read, "error formatting must not consume the response body")
			require.True(t, body.closed)
		})
	}
}

func TestAPIErrorWithoutBody(t *testing.T) {
	err := parseError(errors.New("SDK body-secret"), &http.Response{StatusCode: http.StatusBadRequest})
	require.EqualError(t, err, "[<method> <path>][400 Bad Request][<request_id>]")

	body := &apiErrorTestBody{remaining: 1 << 20}
	require.NoError(t, parseError(nil, &http.Response{Body: body}))
	require.Zero(t, body.read)
	require.True(t, body.closed)

	require.NoError(t, parseError(nil, nil))
	require.ErrorIs(t, parseError(io.ErrUnexpectedEOF, nil), io.ErrUnexpectedEOF)
}
