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

// Package redact masks credentials in values that are printed for debugging
// (HTTP dumps, profile output) so that debug mode does not leak secrets.
package redact

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/tidbcloud/tidbcloud-cli/internal/terminal"
)

const Mask = "***"

// normalize lower-cases a key and strips "-" and "_" so that
// "secret_access_key", "secretAccessKey" and "secret-access-key" all compare equal.
func normalize(key string) string {
	return strings.NewReplacer("-", "", "_", "").Replace(strings.ToLower(key))
}

var sensitiveKeys = map[string]struct{}{
	"apikey":            {},
	"secretkey":         {},
	"credential":        {},
	"credentials":       {},
	"secret":            {},
	"secretaccesskey":   {},
	"accesskeysecret":   {},
	"serviceaccountkey": {},
	"sastoken":          {},
	"azuresastoken":     {},
	"privatekey":        {},
	"oauthclientsecret": {},
	"clientsecret":      {},
	"accesstoken":       {},
	"devicecode":        {},
	"refreshtoken":      {},
	"token":             {},
	"password":          {},
	"rootpassword":      {},
	"sslkeycontent":     {},
}

var sensitiveHeaders = map[string]struct{}{
	"authorization":      {},
	"proxyauthorization": {},
	"cookie":             {},
	"setcookie":          {},
	"xamzsecuritytoken":  {},
	"xapikey":            {},
	"xsecrettoken":       {},
	"xauthtoken":         {},
	"xaccesstoken":       {},
}

// IsSensitiveKey reports whether a JSON field, profile property or query
// parameter name holds a credential.
func IsSensitiveKey(key string) bool {
	_, ok := sensitiveKeys[normalize(key)]
	return ok
}

// isSensitiveQueryParam covers pre-signed URL parameters of S3, GCS, Azure and OSS.
func isSensitiveQueryParam(key string) bool {
	k := normalize(key)
	if IsSensitiveKey(k) || k == "sig" || k == "ossaccesskeyid" {
		return true
	}
	for _, suffix := range []string{"signature", "credential", "securitytoken"} {
		if strings.HasSuffix(k, suffix) {
			return true
		}
	}
	return false
}

// Value returns Mask when key is sensitive, otherwise value unchanged.
func Value(key, value string) string {
	if IsSensitiveKey(key) {
		return Mask
	}
	return value
}

// Any recursively masks sensitive keys in decoded JSON / viper values.
func Any(v interface{}) interface{} {
	switch t := v.(type) {
	case map[string]interface{}:
		out := make(map[string]interface{}, len(t))
		for k, val := range t {
			if IsSensitiveKey(k) {
				out[k] = Mask
			} else {
				out[k] = Any(val)
			}
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(t))
		for i, val := range t {
			out[i] = Any(val)
		}
		return out
	case string:
		// Pre-signed URLs in API responses (export download, import upload,
		// audit log files) carry their signature in the query string.
		// url.Parse also accepts whitespace in query strings; prose starting
		// with a URL must instead redact each embedded URL separately.
		if !strings.ContainsFunc(t, unicode.IsSpace) {
			if u, err := url.Parse(t); err == nil && u.Host != "" && (u.RawQuery != "" || u.User != nil) {
				return URL(u)
			}
		}
		// Diagnostic strings can embed URLs in prose, including inside nested
		// error details. Redact them before JSON encoding escapes separators.
		return Text(t)
	default:
		return v
	}
}

// JSON masks sensitive fields of a JSON body. Non-JSON bodies are not echoed.
func JSON(body []byte) string {
	var v interface{}
	if err := json.Unmarshal(body, &v); err != nil {
		return fmt.Sprintf("<non-JSON body omitted, %d bytes>", len(body))
	}
	out, err := json.Marshal(Any(v))
	if err != nil {
		return fmt.Sprintf("<body omitted, %d bytes>", len(body))
	}
	return string(out)
}

// Headers returns a copy of h with credential-bearing headers masked.
func Headers(h http.Header) http.Header {
	out := h.Clone()
	for k := range out {
		_, sensitive := sensitiveHeaders[normalize(k)]
		if sensitive || IsSensitiveKey(k) {
			out[k] = []string{Mask}
			continue
		}
		switch strings.ToLower(k) {
		case "location", "referer", "content-location":
			for i, value := range out[k] {
				u, err := url.Parse(value)
				if err != nil {
					out[k][i] = Mask
				} else {
					out[k][i] = URL(u)
				}
			}
		}
	}
	return out
}

// terminalHeaders sanitizes the diagnostic copy, never the wire headers.
func terminalHeaders(h http.Header) http.Header {
	out := make(http.Header)
	for key, values := range Headers(h) {
		key = terminal.Sanitize(key)
		for _, value := range values {
			out.Add(key, terminal.Sanitize(value))
		}
	}
	return out
}

// URL returns u as a string with credential-bearing query parameters masked.
func URL(u *url.URL) string {
	if u == nil {
		return ""
	}
	c := *u
	if c.RawQuery != "" {
		q := c.Query()
		for k := range q {
			if isSensitiveQueryParam(k) {
				q[k] = []string{Mask}
			}
		}
		c.RawQuery = q.Encode()
	}
	// Redacted replaces a userinfo password with "xxxxx".
	return c.Redacted()
}

// body echoes a JSON body (masked) and replaces *rc so it can still be read.
// Non-JSON bodies (file uploads, downloads) are never read.
func body(rc *io.ReadCloser, contentType string, contentLength int64) string {
	if rc == nil || *rc == nil || *rc == http.NoBody {
		return ""
	}
	if !strings.Contains(strings.ToLower(contentType), "json") {
		return fmt.Sprintf("<%s body omitted, %d bytes>", terminal.Sanitize(contentType), contentLength)
	}
	data, err := io.ReadAll(*rc)
	(*rc).Close()
	reader := io.Reader(bytes.NewReader(data))
	if err != nil {
		reader = io.MultiReader(reader, errorReader{err})
	}
	*rc = io.NopCloser(reader)
	if err != nil {
		return fmt.Sprintf("<body unreadable: %s>", terminal.Sanitize(err.Error()))
	}
	return JSON(data)
}

// errorReader replays a body read failure after the buffered bytes.
type errorReader struct {
	err error
}

func (r errorReader) Read([]byte) (int, error) {
	return 0, r.err
}

// DumpRequest renders r with credentials masked.
func DumpRequest(r *http.Request) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s %s\n", terminal.Sanitize(r.Method), terminal.Sanitize(URL(r.URL)), terminal.Sanitize(r.Proto))
	host := r.Host
	if host == "" && r.URL != nil {
		host = r.URL.Host
	}
	fmt.Fprintf(&b, "Host: %s\n", terminal.Sanitize(host))
	_ = terminalHeaders(r.Header).Write(&b)
	b.WriteString("\n")
	b.WriteString(body(&r.Body, r.Header.Get("Content-Type"), r.ContentLength))
	b.WriteString("\n")
	return b.String()
}

// DumpResponse renders resp with credentials masked.
func DumpResponse(resp *http.Response) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n", terminal.Sanitize(resp.Proto), terminal.Sanitize(resp.Status))
	_ = terminalHeaders(resp.Header).Write(&b)
	b.WriteString("\n")
	b.WriteString(body(&resp.Body, resp.Header.Get("Content-Type"), resp.ContentLength))
	b.WriteString("\n")
	return b.String()
}

// DebugTransport prints masked request/response dumps to stdout when Debug is set.
type DebugTransport struct {
	Inner http.RoundTripper
	Debug bool
	// OmitBody keeps storage payloads and free-form storage errors out of logs
	// without reading, buffering, or changing the caller's response stream.
	OmitBody bool
}

func NewDebugTransport(inner http.RoundTripper, debug bool) http.RoundTripper {
	if inner == nil {
		inner = http.DefaultTransport
	}
	return &DebugTransport{Inner: inner, Debug: debug}
}

func (dt *DebugTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if dt.Debug {
		request := r
		if dt.OmitBody {
			request = r.Clone(r.Context())
			request.Body = http.NoBody
		}
		fmt.Printf("\n%s", DumpRequest(request))
	}
	resp, err := dt.Inner.RoundTrip(r)
	if err != nil {
		return resp, err
	}
	if dt.Debug {
		response := resp
		if dt.OmitBody {
			clone := *resp
			clone.Body = http.NoBody
			response = &clone
		}
		fmt.Printf("%s\n", DumpResponse(response))
	}
	return resp, err
}

// Apostrophes can occur inside a valid URL path or query, before its signature.
var diagnosticURL = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://[^\s\p{Z}\x{0085}\v<>"]+`)

// Text masks credentials in URLs embedded in diagnostic messages. It does not
// attempt to identify arbitrary secrets in free text.
func Text(message string) string {
	return diagnosticURL.ReplaceAllStringFunc(message, func(value string) string {
		u, err := url.Parse(value)
		if err != nil {
			return Mask
		}
		return URL(u)
	})
}
