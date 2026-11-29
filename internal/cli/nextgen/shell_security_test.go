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
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	api "github.com/tidbcloud/tidbcloud-cli/pkg/tidbcloud/v1beta2/nextgen"

	"github.com/stretchr/testify/require"
	"github.com/xo/usql/env"
	"github.com/xo/usql/handler"
	"github.com/xo/usql/text"
)

func TestShellPromptTreatsAPINamesAsLiteral(t *testing.T) {
	var certificate []byte
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(certificate)
	}))
	defer server.Close()
	certificate = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	oldTransport := http.DefaultTransport
	http.DefaultTransport = server.Client().Transport
	t.Cleanup(func() { http.DefaultTransport = oldTransport })
	oldPrompt := env.Get("PROMPT1")
	t.Cleanup(func() { _ = env.Set("PROMPT1", oldPrompt) })
	t.Setenv(text.CommandUpper()+"_HISTORY", filepath.Join(t.TempDir(), "sql-history"))

	for _, plan := range []planSpec{premiumPlan, essentialV2Plan} {
		for _, tc := range []struct{ name, displayName, want string }{
			{"normal", "normal-cluster", "@normal-cluster"},
			{"percent controls", "cluster-%033]52;c;YXVkaXQ=%007", "@cluster-%033]52;c;YXVkaXQ=%007"},
			{"raw controls", "cluster-\x1b]52;c;YXVkaXQ=\x07name", "@cluster-name"},
			{"literal percent and Unicode", "集群-50%ready", "@集群-50%ready"},
		} {
			t.Run(plan.commandName+"/"+tc.name, func(t *testing.T) {
				instance := api.NewNextgenv1beta2Tidb(tc.displayName, "aws-us-west-2", plan.servicePlan)
				instance.State = api.V1BETA1CLUSTERSTATE_ACTIVE.Ptr()
				// Stop at DSN validation after configuring the prompt, without opening SQL.
				instance.Endpoints = []api.TidbEndpoint{testShellEndpoint(api.ENDPOINTCONNECTIONTYPE_PUBLIC, "invalid/host", 4000)}
				client := &fakeNextGenClient{
					get: func(context.Context, string) (*api.Nextgenv1beta2Tidb, error) { return instance, nil },
					certificate: func(context.Context, string) (*api.V1beta2CaCertificateDownloadUrl, error) {
						return &api.V1beta2CaCertificateDownloadUrl{Uri: api.PtrString(server.URL)}, nil
					},
				}
				h := helperWithNextGenClient(client)
				h.IOStreams.CanPrompt = true
				command := shellCmd(h, plan)
				command.SilenceErrors, command.SilenceUsage = true, true
				command.SetArgs([]string{"-c", "tidb-1", "--password", "unused-test-password"})
				require.ErrorContains(t, command.Execute(), "SQL host must be a hostname or IP address without a port")
				// The connection-state directives require an open dialog. Render the rest
				// through usql itself so percent escapes cannot recreate terminal controls.
				prompt := strings.TrimSuffix(env.Get("PROMPT1"), "%R%#")
				require.Equal(t, tc.want, (&handler.Handler{}).Prompt(prompt))
			})
		}
	}
}

func TestParseEndpointAddressRejectsTerminalControls(t *testing.T) {
	for control := rune(0); control <= 0x9f; control++ {
		if control >= 0x20 && control < 0x7f {
			continue
		}
		t.Run(fmt.Sprintf("U+%04X", control), func(t *testing.T) {
			_, err := parseEndpointAddress("private-" + string(control) + ".example.com:4000")
			require.Error(t, err)
		})
	}
	for _, address := range []string{"private.example.com:4000", "PRIVATE.example.com.:4000", "192.0.2.1:4000", "[2001:db8::1]:4000"} {
		parsed, err := parseEndpointAddress(address)
		require.NoError(t, err)
		require.Equal(t, address, parsed)
	}
}

func TestLoadPrivateEndpointsRejectsTerminalControlHosts(t *testing.T) {
	client := &fakeNextGenClient{
		listPrivate: func(context.Context, string, int32, string) (*api.Nextgenv1beta2ListPrivateEndpointConnectionsResponse, error) {
			return &api.Nextgenv1beta2ListPrivateEndpointConnectionsResponse{
				PrivateEndpointConnections: []api.Nextgenv1beta2PrivateEndpointConnection{
					activePrivateConnection("reset-\x1bc.example.com", "4000"),
					activePrivateConnection("c1-\u009b31m.example.com", "4000"),
					activePrivateConnection("private.example.com", "4000"),
					activePrivateConnection("192.0.2.1", "4000"),
					activePrivateConnection("2001:db8::1", "4001"),
				},
			}, nil
		},
	}
	endpoints, err := loadPrivateEndpoints(context.Background(), client, "tidb-1", api.REGIONCLOUDPROVIDER_AWS, 10)
	require.NoError(t, err)
	require.Len(t, endpoints, 3)
	selected, err := resolvePrivateEndpoint(endpoints, "", func(choices []string) (int, error) {
		require.Equal(t, []string{"private.example.com:4000", "192.0.2.1:4000", "[2001:db8::1]:4001"}, choices)
		return 2, nil
	})
	require.NoError(t, err)
	require.Equal(t, "2001:db8::1", selected.GetHost())
	require.EqualValues(t, 4001, selected.GetPort())
}

func TestResolvePrivateEndpointSanitizesOptionsPreservingSelection(t *testing.T) {
	endpoints := []api.TidbEndpoint{
		testShellEndpoint(api.ENDPOINTCONNECTIONTYPE_PRIVATE_ENDPOINT, "private\x1bc.example.com", 4000),
		testShellEndpoint(api.ENDPOINTCONNECTIONTYPE_PRIVATE_ENDPOINT, "private.example.com", 4000),
	}
	selected, err := resolvePrivateEndpoint(endpoints, "", func(choices []string) (int, error) {
		// Even colliding display labels must continue selecting by original index.
		require.Equal(t, []string{"private.example.com:4000", "private.example.com:4000"}, choices)
		return 1, nil
	})
	require.NoError(t, err)
	require.Same(t, &endpoints[1], selected)
	require.Equal(t, "private\x1bc.example.com", endpoints[0].GetHost())
	_, err = resolvePrivateEndpoint(endpoints, "", nil)
	require.Error(t, err)
	require.NotContains(t, err.Error(), "\x1b")
}
