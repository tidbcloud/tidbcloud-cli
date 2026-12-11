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
	"testing"

	"github.com/tidbcloud/tidbcloud-cli/internal/service/cloud"
	"github.com/tidbcloud/tidbcloud-cli/internal/util"
	api "github.com/tidbcloud/tidbcloud-cli/pkg/tidbcloud/v1beta2/nextgen"

	"github.com/stretchr/testify/require"
)

func TestCreateSanitizesHumanSuccessAndPreservesJSON(t *testing.T) {
	oldTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = oldTransport })
	for _, plan := range []planSpec{premiumPlan, essentialV2Plan} {
		for _, tc := range []struct{ name, id, state string }{
			{"normal", "tidb-1", "CREATING"},
			{"terminal controls", "tidb-1\x1b]52;c;YXVkaXQ=\a", "CREATING\x1b[2K\u0085"},
		} {
			for _, format := range []string{"human", "json"} {
				t.Run(plan.commandName+"/"+tc.name+"/"+format, func(t *testing.T) {
					response, err := json.Marshal(map[string]interface{}{
						"displayName": "test-instance", "regionId": "aws-us-west-2", "servicePlan": plan.servicePlan,
						"tidbId": tc.id, "state": tc.state,
					})
					require.NoError(t, err)
					http.DefaultTransport = redactionTransport(func(r *http.Request) (*http.Response, error) {
						require.Equal(t, http.MethodPost, r.Method)
						require.Equal(t, "/v1beta2/tidbs", r.URL.Path)
						return &http.Response{StatusCode: 200, Status: "200 OK", Header: http.Header{"Content-Type": {"application/json"}},
							Body: io.NopCloser(bytes.NewReader(response)), Request: r}, nil
					})
					client, err := cloud.NewNextGenClientDelegateWithToken("test-token", "https://api.example.test", "")
					require.NoError(t, err)
					h := helperWithNextGenClient(client)
					command := createCmd(h, plan)
					command.SetArgs([]string{"--display-name", "test-instance", "--region", "aws-us-west-2", "--max-rcu", "5000", "--output", format})
					require.NoError(t, command.Execute())
					got := h.IOStreams.Out.(*bytes.Buffer).Bytes()
					if format == "human" {
						require.Equal(t, "Create request accepted for instance tidb-1 (state: CREATING)\n", string(got))
					} else {
						var instance api.Nextgenv1beta2Tidb
						require.NoError(t, json.Unmarshal(got, &instance))
						require.Equal(t, tc.id, instance.GetTidbId())
						require.Equal(t, tc.state, string(instance.GetState()))
					}
				})
			}
		}
	}
}

func TestDeleteSanitizesTargetWithoutTerminal(t *testing.T) {
	for _, plan := range []planSpec{premiumPlan, essentialV2Plan} {
		t.Run(plan.commandName, func(t *testing.T) {
			instance := api.NewNextgenv1beta2Tidb("test-instance", "aws-\x1b]52;c;YXVkaXQ=\aus-west-2\u0085", plan.servicePlan)
			client := &fakeNextGenClient{
				get: func(context.Context, string) (*api.Nextgenv1beta2Tidb, error) { return instance, nil },
				delete: func(context.Context, string) (*api.Nextgenv1beta2Tidb, error) {
					t.Fatal("must require confirmation before deletion")
					return nil, nil
				},
			}
			command := deleteCmd(helperWithNextGenClient(client), plan)
			command.SilenceErrors, command.SilenceUsage = true, true
			command.SetArgs([]string{"-c", "tidb-1"})
			require.EqualError(t, command.Execute(), "the terminal doesn't support prompts; verify instance \"test-instance\" (ID: tidb-1, region: aws-us-west-2) and use --confirm-name with its exact name to delete it")
		})
	}
}

func TestDeleteConfirmationSanitizesTargetAndPreservesGuards(t *testing.T) {
	declined := errors.New("incorrect confirmation string; skipping instance deletion")
	for _, plan := range []planSpec{premiumPlan, essentialV2Plan} {
		for _, metadata := range []struct{ name, region string }{
			{"normal", "aws-us-west-2"},
			{"terminal controls", "aws-\x1b]52;c;YXVkaXQ=\aus-west-2\u0085"},
		} {
			for _, scenario := range []struct {
				name  string
				err   error
				force bool
			}{
				{name: "confirmed"}, {name: "declined", err: declined}, {name: "interrupted", err: util.InterruptError}, {name: "force", force: true},
			} {
				t.Run(plan.commandName+"/"+metadata.name+"/"+scenario.name, func(t *testing.T) {
					instance := api.NewNextgenv1beta2Tidb("test-instance", metadata.region, plan.servicePlan)
					deletes, confirmations := 0, 0
					client := &fakeNextGenClient{
						get: func(_ context.Context, id string) (*api.Nextgenv1beta2Tidb, error) {
							require.Equal(t, "tidb-1", id)
							return instance, nil
						},
						delete: func(_ context.Context, id string) (*api.Nextgenv1beta2Tidb, error) {
							deletes++
							require.Equal(t, "tidb-1", id)
							return instance, nil
						},
					}
					h := helperWithNextGenClient(client)
					h.IOStreams.CanPrompt = !scenario.force
					command := deleteCmdWithConfirm(h, plan, func(target string) (string, error) {
						confirmations++
						require.Equal(t, `"test-instance" (ID: tidb-1, region: aws-us-west-2)`, target)
						return "test-instance", scenario.err
					})
					command.SilenceErrors, command.SilenceUsage = true, true
					args := []string{"-c", "tidb-1"}
					if scenario.force {
						args = append(args, "--force")
					}
					command.SetArgs(args)
					err := command.Execute()
					if scenario.err != nil {
						require.ErrorIs(t, err, scenario.err)
						require.Zero(t, deletes)
						require.Empty(t, h.IOStreams.Out.(*bytes.Buffer).String())
					} else {
						require.NoError(t, err)
						require.Equal(t, 1, deletes)
						require.Equal(t, "Delete request accepted for instance tidb-1\n", h.IOStreams.Out.(*bytes.Buffer).String())
					}
					if scenario.force {
						require.Zero(t, confirmations)
					} else {
						require.Equal(t, 1, confirmations)
					}
					require.Equal(t, metadata.region, instance.GetRegionId(), "display sanitization must not rewrite the API model")
				})
			}
		}
	}
}
