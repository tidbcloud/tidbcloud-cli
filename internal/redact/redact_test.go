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

package redact

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDumpMasksCredentials(t *testing.T) {
	assert := require.New(t)
	const (
		bearer = "BEARER_SECRET_TOKEN"
		aksk   = "AKSK_SECRET"
		sig    = "PRESIGNED_SIG"
		cookie = "SESSION_COOKIE"
	)

	var received []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received, _ = io.ReadAll(r.Body)
		w.Header().Set("Set-Cookie", "s="+cookie)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"` + bearer + `","refresh_token":"` + bearer + `","device_code":"` + bearer + `","user_code":"ABCD-EFGH","name":"me"}`))
	}))
	defer srv.Close()

	var out bytes.Buffer
	body := `{"target":{"s3":{"uri":"s3://b","accessKey":{"id":"AKIA","secret":"` + aksk + `"}}},"password":"` + aksk + `","sasToken":"` + aksk + `","device_code":"` + aksk + `"}`
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/v1?X-Amz-Signature="+sig+"&X-Amz-Credential="+sig+"&sig="+sig+"&plain=1", strings.NewReader(body))
	assert.NoError(err)
	req.Header.Set("Authorization", "Bearer "+bearer)
	req.Header.Set("Content-Type", "application/json")

	out.WriteString(DumpRequest(req))
	resp, err := http.DefaultTransport.RoundTrip(req)
	assert.NoError(err)
	defer resp.Body.Close()
	out.WriteString(DumpResponse(resp))

	dump := out.String()
	for _, secret := range []string{bearer, aksk, sig, cookie} {
		assert.NotContains(dump, secret)
	}
	assert.Contains(dump, `"id":"AKIA"`)
	assert.Contains(dump, "plain=1")
	assert.Contains(dump, `"name":"me"`)
	assert.Contains(dump, `"user_code":"ABCD-EFGH"`)

	// bodies must still be readable by the caller after dumping
	assert.Equal(body, string(received))
	got, _ := io.ReadAll(resp.Body)
	assert.Contains(string(got), bearer)
}

func TestNonJSONBodyIsNotEchoed(t *testing.T) {
	req, _ := http.NewRequest(http.MethodPut, "https://s3/x?X-Amz-Signature=abc", strings.NewReader("FILECONTENT"))
	req.Header.Set("Content-Type", "application/octet-stream")
	dump := DumpRequest(req)
	require.NotContains(t, dump, "FILECONTENT")
	require.NotContains(t, dump, "abc")
	sent, _ := io.ReadAll(req.Body)
	require.Equal(t, "FILECONTENT", string(sent))
}

func TestValueAndAny(t *testing.T) {
	assert := require.New(t)
	assert.Equal(Mask, Value("private-key", "x"))
	assert.Equal(Mask, Value("oauth-client-secret", "x"))
	assert.Equal("x", Value("public-key", "x"))
	assert.Equal("x", Value("serverless-endpoint", "x"))
	got := Any(map[string]interface{}{"public-key": "pk", "private-key": "sk", "access-token": "tk", "token-type": "Bearer"})
	assert.Equal(map[string]interface{}{"public-key": "pk", "private-key": Mask, "access-token": Mask, "token-type": "Bearer"}, got)
	u, _ := url.Parse("https://h/p?a=1")
	assert.Equal("https://h/p?a=1", URL(u))
	u, _ = url.Parse("https://alice:USERINFO_PASS@h/p")
	assert.Equal("https://alice:xxxxx@h/p", URL(u))
	u, _ = url.Parse("https://alice@h/p?a=1")
	assert.Equal("https://alice@h/p?a=1", URL(u))
}

func TestJSONMasksPresignedURLValues(t *testing.T) {
	assert := require.New(t)
	const sig = "PRESIGNED_SIG"
	presigned := "https://b.s3.amazonaws.com/a.csv?X-Amz-Credential=" + sig + "&X-Amz-Signature=" + sig + "&X-Amz-Expires=900"
	body := `{"downloadUrls":[{"name":"a.csv","url":"` + presigned + `"}],` +
		`"uploadUrl":["` + presigned + `"],` +
		`"endpoint":"https://serverless.tidbapi.com","note":"a:b?c"}`
	got := JSON([]byte(body))
	assert.NotContains(got, sig)
	assert.Contains(got, "X-Amz-Expires=900")
	assert.Contains(got, `"name":"a.csv"`)
	assert.Contains(got, `"endpoint":"https://serverless.tidbapi.com"`)
	assert.Contains(got, `"note":"a:b?c"`)
}

func TestAnyMasksURLsEmbeddedInNestedText(t *testing.T) {
	message := "failed to fetch https://storage.example/export?X-Amz-Signature=s3-secret&X-Amz-Expires=900"
	detail := "retry https://storage.example/export?X-Goog-Signature=gcs-secret or https://alice:password-secret@example.test/export?sig=azure-secret"
	original := map[string]interface{}{
		"message": message,
		"details": []interface{}{map[string]interface{}{"note": detail, "token": "token-secret"}},
		"count":   json.Number("1372813089454840200"),
		"enabled": true,
		"empty":   nil,
		"note":    "request failed; see https://docs.example.test/help?language=en",
	}
	before, err := json.Marshal(original)
	require.NoError(t, err)
	safe := Any(original).(map[string]interface{})
	data, err := json.Marshal(safe)
	require.NoError(t, err)
	for _, secret := range []string{"s3-secret", "gcs-secret", "password-secret", "azure-secret", "token-secret"} {
		require.NotContains(t, string(data), secret)
	}
	require.Contains(t, safe["message"], "failed to fetch https://storage.example/export?")
	require.Contains(t, safe["message"], "X-Amz-Expires=900")
	require.Contains(t, safe["details"].([]interface{})[0].(map[string]interface{})["note"], "retry ")
	for _, key := range []string{"count", "enabled", "empty", "note"} {
		require.Equal(t, original[key], safe[key])
	}
	after, err := json.Marshal(original)
	require.NoError(t, err)
	require.Equal(t, before, after, "redaction must not mutate caller-owned data")
}

func TestAnyMasksURLsAtStartOfDiagnosticText(t *testing.T) {
	for _, separator := range []string{" failed see ", "\nretry ", "\u00a0retry "} {
		t.Run(separator, func(t *testing.T) {
			prefix := "https://docs.example.test/help?language=en" + separator
			message := prefix + "https://storage.example/export?X-Amz-Signature=signature-secret&X-Amz-Expires=900"
			original := map[string]interface{}{
				"details": []interface{}{map[string]interface{}{"message": message}},
			}
			safe := Any(original).(map[string]interface{})
			got := safe["details"].([]interface{})[0].(map[string]interface{})["message"].(string)
			require.NotContains(t, got, "signature-secret")
			require.Contains(t, got, prefix)
			require.Contains(t, got, "X-Amz-Expires=900")
			body, err := json.Marshal(original)
			require.NoError(t, err)
			require.NotContains(t, JSON(body), "signature-secret")
			require.Equal(t, message, original["details"].([]interface{})[0].(map[string]interface{})["message"])
		})
	}
}

func TestAnyPreservesWholeURLRedaction(t *testing.T) {
	for _, value := range []string{
		"https://alice:password-secret'part@example.test/export?sig=signature-secret&plain=1",
		"//alice:password-secret@example.test/export?sig=signature-secret&plain=1",
	} {
		got := Any(value).(string)
		require.NotContains(t, got, "password-secret")
		require.NotContains(t, got, "signature-secret")
		require.Contains(t, got, "plain=1")
	}
}

func TestCredentialNamesMaskedAcrossJSONHeadersAndQueries(t *testing.T) {
	for _, key := range []string{"apiKey", "API_KEY", "api-key", "secretKey", "secret_key", "credential", "credentials"} {
		t.Run(key, func(t *testing.T) {
			original := map[string]interface{}{"details": []interface{}{map[string]interface{}{key: "credential-secret", "name": "keep", "keyId": "public-id"}}}
			encoded, err := json.Marshal(original)
			require.NoError(t, err)
			got := JSON(encoded)
			require.NotContains(t, got, "credential-secret")
			require.Contains(t, got, "public-id")
			require.Contains(t, got, "keep")
			require.Contains(t, string(encoded), "credential-secret", "input is unchanged")
			u, err := url.Parse("https://example.test/?" + key + "=credential-secret&plain=1")
			require.NoError(t, err)
			require.NotContains(t, URL(u), "credential-secret")
			require.Contains(t, URL(u), "plain=1")
		})
	}
	original := http.Header{}
	for _, key := range []string{"X-Api-Key", "X_API_KEY", "X-Secret-Token", "XSecretToken", "X-Auth-Token", "X-Access-Token", "Api-Key", "Secret-Key", "Credentials"} {
		original.Set(key, "header-secret")
	}
	original.Set("X-Request-Id", "request-123")
	original.Set("Content-Type", "application/json")
	got := Headers(original)
	require.NotContains(t, fmt.Sprint(got), "header-secret")
	require.Equal(t, "request-123", got.Get("X-Request-Id"))
	require.Equal(t, "application/json", got.Get("Content-Type"))
	require.Equal(t, "header-secret", original.Get("X-Api-Key"))
}

func TestDebugMetadataCannotInjectTerminalControls(t *testing.T) {
	const unsafe = "before\x1b]52;c;YXVkaXQ=\aafter"
	req, err := http.NewRequest(http.MethodGet, "https://example.test/", nil)
	require.NoError(t, err)
	req.Host = unsafe
	req.Header.Set("X-Request-Id", unsafe)
	resp := &http.Response{Proto: "HTTP/1.1", Status: "403 " + unsafe,
		Header: req.Header.Clone(), Body: http.NoBody}
	for _, dump := range []string{DumpRequest(req), DumpResponse(resp)} {
		require.NotContains(t, dump, "\x1b")
		require.NotContains(t, dump, "YXVkaXQ=")
		require.Contains(t, dump, "beforeafter")
		require.Contains(t, dump, "X-Request-Id:")
	}
	require.Equal(t, unsafe, req.Host)
	require.Equal(t, unsafe, req.Header.Get("X-Request-Id"))
	require.Equal(t, unsafe, resp.Header.Get("X-Request-Id"))
}

func TestOmittedBodyMetadataSanitizesContentType(t *testing.T) {
	const contentType = "application/octet-stream\u009b2J"
	resp := &http.Response{Proto: "HTTP/1.1", Status: "200 OK",
		Header: http.Header{"Content-Type": {contentType}},
		Body:   io.NopCloser(strings.NewReader("DOWNLOAD_PAYLOAD")), ContentLength: 16}
	defer resp.Body.Close()
	dump := DumpResponse(resp)
	require.NotContains(t, dump, "\u009b")
	require.NotContains(t, dump, "DOWNLOAD_PAYLOAD")
	require.Contains(t, dump, "body omitted")
	require.Equal(t, contentType, resp.Header.Get("Content-Type"))
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, "DOWNLOAD_PAYLOAD", string(data))
}

func TestDiagnosticURLApostrophesDoNotExposeSignatures(t *testing.T) {
	for _, message := range []string{
		"failed to fetch https://storage.example/it's.csv?X-Amz-Signature=SIGNATURE_SECRET&plain=1",
		"failed to fetch 'https://storage.example/file?X-Amz-Signature=SIGNATURE_SECRET&plain=1'",
		"failed to fetch https://storage.example/file?name=O'Reilly&X-Amz-Signature=SIGNATURE_SECRET",
	} {
		got := JSON([]byte(fmt.Sprintf(`{"message":%q}`, message)))
		require.NotContains(t, got, "SIGNATURE_SECRET")
		require.Contains(t, got, "storage.example")
		require.NotContains(t, Text(message), "SIGNATURE_SECRET")
	}
}
