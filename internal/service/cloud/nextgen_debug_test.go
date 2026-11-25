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
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"testing"

	api "github.com/tidbcloud/tidbcloud-cli/pkg/tidbcloud/v1beta2/nextgen"

	"github.com/stretchr/testify/require"
)

func TestNextGenSDKDebugDoesNotDumpCredentials(t *testing.T) {
	var logs bytes.Buffer
	originalOutput := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(originalOutput) })

	for _, debug := range []bool{false, true} {
		t.Run(fmt.Sprintf("debug=%t", debug), func(t *testing.T) {
			logs.Reset()
			calls := 0
			const signedURL = "https://storage.example.test/ca?X-Amz-Signature=response-secret"
			transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				require.Equal(t, "Bearer request-secret", r.Header.Get("Authorization"))
				body := `{}`
				switch r.URL.Path {
				case "/v1beta2/tidbs/tidb-1:resetRootPassword":
					require.Equal(t, http.MethodPost, r.Method)
					data, err := io.ReadAll(r.Body)
					require.NoError(t, err)
					require.JSONEq(t, `{"rootPassword":"password-secret"}`, string(data))
				case "/v1beta2/tidbs/tidb-1/caCertificateUrl":
					require.Equal(t, http.MethodGet, r.Method)
					body = fmt.Sprintf(`{"uri":%q}`, signedURL)
				default:
					t.Fatalf("unexpected request: %s", r.URL.Path)
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Header:     http.Header{"Content-Type": {"application/json"}, "Set-Cookie": {"session=cookie-secret"}},
					Body:       io.NopCloser(strings.NewReader(body)),
					Request:    r,
				}, nil
			})
			client, err := newNextGenClientDelegate(NewTransportWithBearToken(transport, "request-secret"), "https://example.test")
			require.NoError(t, err)
			client.client.GetConfig().Debug = debug
			require.NoError(t, client.ResetRootPassword(context.Background(), "tidb-1", api.NewTidbServiceResetRootPasswordBody("password-secret")))
			certificate, err := client.GetCACertificateDownloadURL(context.Background(), "tidb-1")
			require.NoError(t, err)
			require.Equal(t, signedURL, certificate.GetUri(), "disabling dumps must preserve response decoding")
			require.Equal(t, 2, calls)
			require.Empty(t, logs.String(), "the SDK must not log raw HTTP data even when Debug is enabled")
		})
	}
}
