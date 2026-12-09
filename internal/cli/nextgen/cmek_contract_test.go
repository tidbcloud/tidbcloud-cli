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

package nextgen

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tidbcloud/tidbcloud-cli/internal/service/cloud"
)

func TestCreateCMEKAsyncAPIContract(t *testing.T) {
	for _, provider := range []string{"aws", "alicloud"} {
		for _, outcome := range []string{"success", "failed", "forbidden", "cancel", "missing ID", "unknown state", "expired", "poll forbidden", "mismatched ID", "pending then success"} {
			t.Run(provider+"/"+outcome, func(t *testing.T) {
				region, arn, keyField, principal := "aws-us-west-2", "arn:aws:kms:us-west-2:123456789012:key/test", "awsKms", `{"servicePlan":"Premium","aws":{"accountId":"123456789012","externalId":"org-1"}}`
				if provider == "alicloud" {
					region, arn, keyField, principal = "alicloud-cn-hongkong", "acs:kms:cn-hongkong:123456789012:key/test", "aliyunKms", `{"servicePlan":"Premium","aliyun":{"accountId":"123456789012"}}`
				}
				var validated atomic.Bool
				var creates, starts, polls atomic.Int32
				server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					require.Equal(t, "Bearer local-test-token", r.Header.Get("Authorization"))
					switch r.Method + " " + r.URL.Path {
					case "GET /v1beta2/cmeks:principal":
						_, _ = fmt.Fprint(w, principal)
					case "POST /v1beta2/cmeks:verifyPrincipal":
						// The legacy endpoint succeeds but cannot satisfy the create guard.
						_, _ = fmt.Fprint(w, `{"valid":true}`)
					case "POST /v1beta2/cmeks:validate":
						starts.Add(1)
						var body map[string]any
						require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
						require.Equal(t, map[string]any{"regionId": region, "servicePlan": "Premium", keyField: map[string]any{"kmsKeyArn": arn}}, body)
						if outcome == "forbidden" {
							w.WriteHeader(http.StatusForbidden)
							_, _ = fmt.Fprint(w, `{"code":403,"message":"register permission denied"}`)
							return
						}
						if outcome == "missing ID" {
							_, _ = fmt.Fprint(w, `{"state":"VALIDATING"}`)
							return
						}
						_, _ = fmt.Fprint(w, `{"validationId":"55","state":"VALIDATING"}`)
					case "GET /v1beta2/cmeks/validations/55":
						poll := polls.Add(1)
						if outcome == "poll forbidden" {
							w.WriteHeader(http.StatusForbidden)
							_, _ = fmt.Fprint(w, `{"code":403,"message":"validation read permission denied"}`)
							return
						}
						state, expiry := "SUCCEEDED", time.Now().Add(5*time.Minute)
						if outcome == "pending then success" && poll == 1 {
							state = "VALIDATING"
						}
						switch outcome {
						case "failed":
							state = "FAILED"
						case "cancel":
							state = "VALIDATING"
						case "unknown state":
							state = "NEW_UNKNOWN_STATE"
						case "expired":
							expiry = time.Now().Add(-time.Minute)
						}
						if state == "SUCCEEDED" && outcome != "expired" && outcome != "mismatched ID" {
							validated.Store(true)
						}
						id := "55"
						if outcome == "mismatched ID" {
							id = "56"
						}
						_ = json.NewEncoder(w).Encode(map[string]any{"validationId": id, "state": state, "expireTime": expiry.UTC().Format(time.RFC3339), "failureMessage": "key policy denies encryption", "failure": map[string]any{"reason": "ACCESS_DENIED", "guidance": "grant encrypt and decrypt"}})
					case "POST /v1beta2/tidbs":
						creates.Add(1)
						if !validated.Load() {
							w.WriteHeader(http.StatusPreconditionFailed)
							_, _ = fmt.Fprint(w, `{"code":412,"message":"no successful validation of this key in the last 10 minutes"}`)
							return
						}
						_, _ = fmt.Fprint(w, `{"tidbId":"123","displayName":"test","regionId":"`+region+`","servicePlan":"Premium"}`)
					default:
						t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
						http.NotFound(w, r)
					}
				}))
				defer server.Close()
				ca := filepath.Join(t.TempDir(), "ca.pem")
				require.NoError(t, os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600))
				client, err := cloud.NewNextGenClientDelegateWithToken("local-test-token", server.URL, ca)
				require.NoError(t, err)
				cmd := createCmd(helperWithNextGenClient(client), premiumPlan)
				cmd.SilenceErrors, cmd.SilenceUsage = true, true
				if outcome == "cancel" {
					ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
					defer cancel()
					cmd.SetContext(ctx)
				}
				cmd.SetArgs([]string{"-n", "test", "-r", region, "--max-rcu", "5000", "--encryption", "cmek", "--cmek-key-arn", arn, "-o", "json"})
				err = cmd.Execute()
				if outcome == "success" || outcome == "pending then success" {
					require.NoError(t, err)
					require.EqualValues(t, 1, creates.Load())
					require.Positive(t, polls.Load())
					if outcome == "pending then success" {
						require.EqualValues(t, 2, polls.Load())
					}
				} else {
					require.Error(t, err)
					require.Zero(t, creates.Load(), "validation failures must never reach create")
					switch outcome {
					case "failed":
						require.ErrorContains(t, err, "key policy denies encryption")
						require.ErrorContains(t, err, "grant encrypt and decrypt")
					case "forbidden":
						require.ErrorContains(t, err, "register permission denied")
					case "cancel":
						require.ErrorIs(t, err, context.DeadlineExceeded)
					case "missing ID":
						require.ErrorContains(t, err, "validation ID")
					case "unknown state":
						require.ErrorContains(t, err, "NEW_UNKNOWN_STATE")
					case "expired":
						require.ErrorContains(t, err, "expired")
					case "poll forbidden":
						require.ErrorContains(t, err, "validation read permission denied")
					case "mismatched ID":
						require.ErrorContains(t, err, "validation ID")
					}
				}
				require.EqualValues(t, 1, starts.Load())
			})
		}
	}
}
