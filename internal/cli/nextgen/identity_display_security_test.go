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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"testing"

	"github.com/tidbcloud/tidbcloud-cli/internal/service/cloud"
	"github.com/tidbcloud/tidbcloud-cli/internal/util"
	api "github.com/tidbcloud/tidbcloud-cli/pkg/tidbcloud/v1beta2/nextgen"

	"github.com/stretchr/testify/require"
)

func TestInteractiveIdentityDisplayKeepsRequestIDs(t *testing.T) {
	oldTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = oldTransport })
	for _, plan := range []planSpec{premiumPlan, essentialV2Plan} {
		for _, identity := range []struct{ name, id string }{
			{"normal", "123"},
			{"terminal controls", "123\x1b]52;c;YXVkaXQ=\a\u0085"},
		} {
			for _, action := range []struct {
				name, format, want string
				enabled            bool
			}{
				{name: "password", want: "Root password reset for instance 123\n"},
				{name: "public enable", format: "human", enabled: true, want: "Enable request accepted for the public endpoint of instance 123\n"},
				{name: "public disable", format: "human", want: "Disable request accepted for the public endpoint of instance 123\n"},
				{name: "public enable JSON", format: "json", enabled: true},
				{name: "public disable JSON", format: "json"},
			} {
				t.Run(plan.commandName+"/"+identity.name+"/"+action.name, func(t *testing.T) {
					instance := api.NewNextgenv1beta2Tidb("test-instance", "aws-us-west-2", plan.servicePlan)
					instance.SetTidbId(identity.id)
					instanceJSON, err := json.Marshal(instance)
					require.NoError(t, err)
					listJSON, err := json.Marshal(&api.V1beta2ListTidbsResponse{Tidbs: []api.Nextgenv1beta2Tidb{*instance}})
					require.NoError(t, err)
					settingJSON, err := json.Marshal(map[string]interface{}{"tidbId": identity.id, "enabled": action.enabled})
					require.NoError(t, err)
					mutations, confirmations := 0, 0
					http.DefaultTransport = redactionTransport(func(r *http.Request) (*http.Response, error) {
						data := instanceJSON
						switch r.Method {
						case http.MethodGet:
							if r.URL.Path == "/v1beta2/tidbs" {
								require.Equal(t, string(plan.queryPlan), r.URL.Query().Get("servicePlan"))
								data = listJSON
							} else {
								require.Equal(t, "/v1beta2/tidbs/"+identity.id, r.URL.Path)
							}
						case http.MethodPost:
							mutations++
							require.Equal(t, "/v1beta2/tidbs/"+identity.id+":resetRootPassword", r.URL.Path)
							var request map[string]interface{}
							require.NoError(t, json.NewDecoder(r.Body).Decode(&request))
							require.Equal(t, map[string]interface{}{"rootPassword": "test-password"}, request)
							data = []byte(`{}`)
						case http.MethodPatch:
							mutations++
							require.Equal(t, "/v1beta2/tidbs/"+identity.id+"/publicConnectionSetting", r.URL.Path)
							var request map[string]interface{}
							require.NoError(t, json.NewDecoder(r.Body).Decode(&request))
							require.Equal(t, map[string]interface{}{"enabled": action.enabled}, request)
							data = settingJSON
						default:
							t.Fatalf("unexpected method %s", r.Method)
						}
						return &http.Response{StatusCode: 200, Status: "200 OK", Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewReader(data)), Request: r}, nil
					})
					client, err := cloud.NewNextGenClientDelegateWithToken("test-token", "https://api.example.test", "")
					require.NoError(t, err)
					h := helperWithNextGenClient(client)
					h.IOStreams.CanPrompt = true
					var selected *api.Nextgenv1beta2Tidb
					selectFirst := func(ctx context.Context, c cloud.NextGenClient, p planSpec, _ int32) (*api.Nextgenv1beta2Tidb, error) {
						instances, err := retrieveTiDBs(ctx, c, p, 10)
						if err != nil {
							return nil, err
						}
						require.Len(t, instances, 1)
						selected = &instances[0]
						return selected, nil
					}
					if action.name == "password" {
						command := passwordCmdWithDependencies(h, plan, selectFirst, func() (string, error) { return "test-password", nil })
						require.NoError(t, command.Execute())
					} else {
						command := publicEndpointActionCmd(h, plan, action.enabled, selectFirst, func(id string) error {
							confirmations++
							require.Equal(t, identity.id, id)
							return nil
						})
						command.SetArgs([]string{"--output", action.format})
						require.NoError(t, command.Execute())
					}
					require.Equal(t, 1, mutations)
					require.NotNil(t, selected)
					require.Equal(t, identity.id, selected.GetTidbId())
					if action.format != "" && !action.enabled {
						require.Equal(t, 1, confirmations)
					} else {
						require.Zero(t, confirmations)
					}
					out := h.IOStreams.Out.(*bytes.Buffer).Bytes()
					if action.format == "json" {
						var setting api.V1beta2PublicConnectionSetting
						require.NoError(t, json.Unmarshal(out, &setting))
						require.Equal(t, identity.id, setting.GetTidbId())
						require.Equal(t, action.enabled, setting.GetEnabled())
					} else {
						require.Equal(t, action.want, string(out))
					}
				})
			}
		}
	}
}

func TestEndpointConfirmationsSanitizeRenderedIDs(t *testing.T) {
	for _, identity := range []struct{ name, id, connectionID, wantID, wantConnection string }{
		{"normal", "123", "456", "123", "456"},
		{"instance controls", "123\x1b]52;c;YXVkaXQ=\a\u0085", "456", "123", "456"},
		{"connection controls", "123", "456\x1b]52;c;YXVkaXQ=\a\u0085", "123", "456"},
		{"percent and Unicode", "123%s中文", "456%s中文", "123%s中文", "456%s中文"},
	} {
		for _, action := range []string{"public disable", "private unbind"} {
			t.Run(identity.name+"/"+action, func(t *testing.T) {
				out, err := captureEndpointConfirmation(t, func() error {
					if action == "public disable" {
						return confirmDisablePublicEndpoint(identity.id)
					}
					return confirmUnbindPrivateEndpoint(identity.id, identity.connectionID)
				})
				// Empty input stops before confirmation, after Survey has rendered the prompt.
				require.Error(t, err)
				require.NotContains(t, out, "\x1b]52;")
				require.NotContains(t, out, "YXVkaXQ=")
				require.NotContains(t, out, "\u0085")
				if action == "public disable" {
					require.Contains(t, out, "Disabling the public endpoint of instance "+identity.wantID+" interrupts public connections.")
				} else {
					require.Contains(t, out, "Unbinding connection "+identity.wantConnection+" from instance "+identity.wantID+" interrupts private traffic.")
				}
			})
		}
	}
}

func captureEndpointConfirmation(t *testing.T, confirm func() error) (string, error) {
	t.Helper()
	input, err := os.CreateTemp(t.TempDir(), "input")
	require.NoError(t, err)
	defer input.Close()
	output, err := os.CreateTemp(t.TempDir(), "output")
	require.NoError(t, err)
	defer output.Close()
	oldIn, oldOut, oldErr := os.Stdin, os.Stdout, os.Stderr
	os.Stdin, os.Stdout, os.Stderr = input, output, output
	defer func() { os.Stdin, os.Stdout, os.Stderr = oldIn, oldOut, oldErr }()
	promptErr := confirm()
	data, err := os.ReadFile(output.Name())
	require.NoError(t, err)
	return string(data), promptErr
}

func TestPrivateUnbindPreservesIDsAndConfirmationGuards(t *testing.T) {
	for _, plan := range []planSpec{premiumPlan, essentialV2Plan} {
		for _, scenario := range []struct {
			name  string
			err   error
			force bool
		}{
			{name: "confirmed"}, {name: "force", force: true}, {name: "declined", err: errors.New("declined")}, {name: "interrupted", err: util.InterruptError},
		} {
			t.Run(plan.commandName+"/"+scenario.name, func(t *testing.T) {
				id, connectionID := "00123", "conn-\x1b]52;c;YXVkaXQ=\a"
				connection := &api.Nextgenv1beta2PrivateEndpointConnection{}
				connection.SetTidbId(id)
				connection.SetPrivateEndpointConnectionId(connectionID)
				confirmations, deletes := 0, 0
				client := &fakeNextGenClient{
					get: func(_ context.Context, got string) (*api.Nextgenv1beta2Tidb, error) {
						require.Equal(t, id, got)
						return api.NewNextgenv1beta2Tidb("test-instance", "aws-us-west-2", plan.servicePlan), nil
					},
					getPrivate: func(_ context.Context, gotID, gotConnection string) (*api.Nextgenv1beta2PrivateEndpointConnection, error) {
						require.Equal(t, id, gotID)
						require.Equal(t, connectionID, gotConnection)
						return connection, nil
					},
					unbindPrivate: func(_ context.Context, gotID, gotConnection string) (*api.Nextgenv1beta2PrivateEndpointConnection, error) {
						deletes++
						require.Equal(t, id, gotID)
						require.Equal(t, connectionID, gotConnection)
						return connection, nil
					},
				}
				h := helperWithNextGenClient(client)
				h.IOStreams.CanPrompt = !scenario.force
				command := privateEndpointActionCmd(h, plan, "unbind", func(gotID, gotConnection string) error {
					confirmations++
					require.Equal(t, id, gotID)
					require.Equal(t, connectionID, gotConnection)
					return scenario.err
				})
				command.SilenceErrors, command.SilenceUsage = true, true
				args := []string{"-c", id, "--connection-id", connectionID}
				if scenario.force {
					args = append(args, "--force")
				}
				command.SetArgs(args)
				err := command.Execute()
				if scenario.err != nil {
					require.ErrorIs(t, err, scenario.err)
					require.Zero(t, deletes)
				} else {
					require.NoError(t, err)
					require.Equal(t, 1, deletes)
					var result api.Nextgenv1beta2PrivateEndpointConnection
					require.NoError(t, json.Unmarshal(h.IOStreams.Out.(*bytes.Buffer).Bytes(), &result))
					require.Equal(t, id, result.GetTidbId())
					require.Equal(t, connectionID, result.GetPrivateEndpointConnectionId())
				}
				if scenario.force {
					require.Zero(t, confirmations)
				} else {
					require.Equal(t, 1, confirmations)
				}
			})
		}
	}
}
