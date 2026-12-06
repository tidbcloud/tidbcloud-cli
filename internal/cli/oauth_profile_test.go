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

package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tidbcloud/tidbcloud-cli/internal"
	"github.com/tidbcloud/tidbcloud-cli/internal/config"
	"github.com/tidbcloud/tidbcloud-cli/internal/config/store"
	"github.com/tidbcloud/tidbcloud-cli/internal/iostream"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"
)

type oauthProfileTransport func(*http.Request) (*http.Response, error)

func (f oauthProfileTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestOAuthExplicitProfilePreservesLegacyKeyringIdentity(t *testing.T) {
	if err := store.AssertKeyringSupported(); err != nil {
		t.Skip("OS Keyring prerequisites unavailable")
	}
	for _, selection := range []struct {
		name, account, flag, active string
		marker                      string
		both                        bool
	}{
		{name: "mixed account/default profile", account: "TeSt", active: "TeSt"},
		{name: "mixed account/lowercase -P", account: "TeSt", flag: "test", active: "test"},
		{name: "mixed account/mixed-case -P", account: "TeSt", flag: "tEsT", active: "test"},
		{name: "lowercase account/default profile", account: "test", active: "TeSt"},
		{name: "lowercase account/lowercase -P", account: "test", flag: "test", active: "test"},
		{name: "lowercase account/mixed-case -P", account: "test", flag: "tEsT", active: "test"},
		{name: "both accounts/default profile", account: "TeSt", active: "TeSt", both: true},
		{name: "both accounts/lowercase -P", account: "test", flag: "test", active: "test", both: true},
		{name: "both accounts/mixed-case -P", account: "test", flag: "tEsT", active: "test", both: true},
		{name: "both accounts/mixed marker overrides -P", account: "TeSt", flag: "test", active: "test", marker: "TeSt", both: true},
		{name: "both accounts/lowercase marker overrides default", account: "test", active: "TeSt", marker: "test", both: true},
	} {
		for _, action := range []string{"secure login", "plaintext login", "logout"} {
			t.Run(selection.name+"/"+action, func(t *testing.T) {
				keyring.MockInit()
				t.Cleanup(keyring.MockInit)
				viper.Reset()
				t.Cleanup(viper.Reset)
				previousProfile := config.ActiveProfileName()
				t.Cleanup(func() { config.SetActiveProfile(previousProfile) })
				path := filepath.Join(t.TempDir(), "config.toml")
				// This is an old configuration, before token-keyring-account existed.
				require.NoError(t, os.WriteFile(path, []byte(`current-profile = "TeSt"
[test]
token-type = "Bearer"
token-expired-at = 2099-01-01T00:00:00Z
oauth-endpoint = "https://oauth.example.test"
[other]
private-key = "other-private"
`), 0600))
				viper.SetConfigFile(path)
				require.NoError(t, viper.ReadInConfig())
				if selection.marker != "" {
					viper.Set("test.token-keyring-account", selection.marker)
				}
				require.NoError(t, store.Set(selection.account, "legacy-token"))
				alternate := "test"
				if selection.account == "test" {
					alternate = "TeSt"
				}
				if selection.both {
					require.NoError(t, store.Set(alternate, "older-token"))
				}
				require.NoError(t, store.Set("other", "other-token"))

				requests := 0
				originalTransport := http.DefaultTransport
				t.Cleanup(func() { http.DefaultTransport = originalTransport })
				http.DefaultTransport = oauthProfileTransport(func(req *http.Request) (*http.Response, error) {
					requests++
					require.Equal(t, selection.active, config.ActiveProfileName(), "the root command must select the expected profile")
					require.Equal(t, "oauth.example.test", req.URL.Host)
					require.Equal(t, http.MethodPost, req.Method)
					body := "{}"
					switch req.URL.Path {
					case "/v1/device_authorization":
						require.NotEqual(t, "logout", action)
						body = `{"device_code":"device-code","user_code":"user-code","verification_uri_complete":"https://oauth.example.test/verify","expires_in":60,"interval":0}`
					case "/v1/token":
						require.NotEqual(t, "logout", action)
						body = `{"access_token":"new-token","token_type":"Bearer","expires_in":3600}`
					case "/v1/revoke":
						require.Equal(t, "logout", action)
						var payload map[string]interface{}
						require.NoError(t, json.NewDecoder(req.Body).Decode(&payload))
						require.Equal(t, "legacy-token", payload["token"], "logout must read and revoke the legacy credential")
					default:
						t.Fatalf("unexpected OAuth request: %s", req.URL.Path)
					}
					return &http.Response{StatusCode: http.StatusOK, Request: req,
						Header: http.Header{"Content-Type": {"application/json"}},
						Body:   io.NopCloser(strings.NewReader(body))}, nil
				})
				args := []string{"auth", "login"}
				if selection.flag != "" {
					args = append(args, "-P", selection.flag)
				}
				if action == "plaintext login" {
					args = append(args, "--insecure-storage")
				} else if action == "logout" {
					args[1] = "logout"
				}
				cmd := RootCmd(&internal.Helper{IOStreams: iostream.Test()})
				cmd.SetArgs(args)
				require.NoError(t, cmd.ExecuteContext(t.Context()))

				persisted := viper.New()
				persisted.SetConfigFile(path)
				require.NoError(t, persisted.ReadInConfig())
				token, err := store.Get(selection.account)
				if action == "secure login" {
					require.NoError(t, err)
					require.Equal(t, "new-token", token)
					require.Equal(t, selection.account, persisted.GetString("test.token-keyring-account"))
					require.Empty(t, persisted.GetString("test.access-token"))
				} else {
					require.ErrorIs(t, err, keyring.ErrNotFound, "the legacy credential must be removed")
					require.False(t, persisted.IsSet("test.token-keyring-account"))
					if action == "plaintext login" {
						require.Equal(t, "new-token", persisted.GetString("test.access-token"))
					} else {
						require.False(t, persisted.IsSet("test.access-token"))
						require.False(t, persisted.IsSet("test.token-type"))
						require.False(t, persisted.IsSet("test.token-expired-at"))
					}
				}
				_, err = store.Get(alternate)
				require.ErrorIs(t, err, keyring.ErrNotFound, "updates and logout must not leave another token for the same profile")
				other, err := store.Get("other")
				require.NoError(t, err)
				require.Equal(t, "other-token", other)
				require.Equal(t, "other-private", persisted.GetString("other.private-key"))
				require.Equal(t, "TeSt", persisted.GetString("current-profile"))
				if action == "logout" {
					require.Equal(t, 1, requests)
				} else {
					require.Equal(t, 2, requests)
				}
			})
		}
	}
}
