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
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/gohxs/readline"
	"github.com/stretchr/testify/require"
	"github.com/tidbcloud/tidbcloud-cli/internal"
	"github.com/tidbcloud/tidbcloud-cli/internal/cli/serverless"
	branchcmd "github.com/tidbcloud/tidbcloud-cli/internal/cli/serverless/branch"
	"github.com/tidbcloud/tidbcloud-cli/internal/iostream"
	"github.com/tidbcloud/tidbcloud-cli/internal/mock"
	"github.com/tidbcloud/tidbcloud-cli/internal/service/cloud"
	branchapi "github.com/tidbcloud/tidbcloud-cli/pkg/tidbcloud/v1beta1/serverless/branch"
	clusterapi "github.com/tidbcloud/tidbcloud-cli/pkg/tidbcloud/v1beta1/serverless/cluster"
	"github.com/xo/usql/env"
	"github.com/xo/usql/text"
)

// SSL_CERT_FILE must trust the isolated local MySQL CA for legacy TLS verification.
// SQL and passwords are deliberately provided through different files.
func TestLegacyShellPasswordFileSQL(t *testing.T) {
	address := os.Getenv("TICLOUD_TEST_MYSQL_ADDR")
	if address == "" {
		t.Skip("set TICLOUD_TEST_MYSQL_ADDR and SSL_CERT_FILE for local TLS integration")
	}
	host, port, err := net.SplitHostPort(address)
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1", host)
	portNumber, err := strconv.Atoi(port)
	require.NoError(t, err)
	user := os.Getenv("TICLOUD_TEST_MYSQL_USER")
	if user == "" {
		user = "root"
	}
	password := os.Getenv("TICLOUD_TEST_MYSQL_PASSWORD")
	oldPrompt := env.Get("PROMPT1")
	t.Cleanup(func() { _ = env.Set("PROMPT1", oldPrompt) })
	t.Setenv(text.CommandUpper()+"_HISTORY", filepath.Join(t.TempDir(), "history"))
	for _, name := range []string{"serverless", "branch"} {
		t.Run(name, func(t *testing.T) {
			client := new(mock.TiDBCloudClient)
			payload := []byte(fmt.Sprintf(`{"displayName":"local-fixture","region":{},"endpoints":{"public":{"host":%q,"port":%d}}}`, host, portNumber))
			if name == "serverless" {
				result := &clusterapi.TidbCloudOpenApiserverlessv1beta1Cluster{}
				require.NoError(t, json.Unmarshal(payload, result))
				client.On("GetCluster", context.Background(), "cluster-1", clusterapi.CLUSTERSERVICEGETCLUSTERVIEWPARAMETER_BASIC).Return(result, nil).Once()
			} else {
				result := &branchapi.Branch{}
				require.NoError(t, json.Unmarshal(payload, result))
				client.On("GetBranch", context.Background(), "cluster-1", "branch-1", branchapi.BRANCHSERVICEGETBRANCHVIEWPARAMETER_BASIC).Return(result, nil).Once()
			}
			h := &internal.Helper{IOStreams: iostream.Test(), Client: func() (cloud.TiDBCloudClient, error) { return client, nil }}
			cmd := serverless.ShellCmd(h)
			args := []string{"-c", "cluster-1", "-u", user}
			if name == "branch" {
				cmd = branchcmd.ShellCmd(h)
				args = append(args, "-b", "branch-1")
			}
			path := filepath.Join(t.TempDir(), "password")
			require.NoError(t, os.WriteFile(path, []byte(password+"\n"), 0600))
			args = append(args, "--password-file", path)
			input, err := os.CreateTemp(t.TempDir(), "sql")
			require.NoError(t, err)
			defer input.Close()
			_, err = input.WriteString("SELECT 'password-file-sql-ok';\nSHOW STATUS LIKE 'Ssl_cipher';\n")
			require.NoError(t, err)
			_, err = input.Seek(0, 0)
			require.NoError(t, err)
			output, err := os.CreateTemp(t.TempDir(), "output")
			require.NoError(t, err)
			defer output.Close()
			oldIn, oldOut := os.Stdin, os.Stdout
			os.Stdin, os.Stdout = input, output
			defer func() { os.Stdin, os.Stdout = oldIn, oldOut }()
			oldReadIn, oldReadOut, oldReadErr := readline.Stdin, readline.Stdout, readline.Stderr
			readline.Stdin, readline.Stdout, readline.Stderr = input, output, output
			defer func() { readline.Stdin, readline.Stdout, readline.Stderr = oldReadIn, oldReadOut, oldReadErr }()
			cmd.SilenceUsage, cmd.SilenceErrors = true, true
			cmd.SetArgs(args)
			require.NoError(t, cmd.Execute())
			client.AssertExpectations(t)
			data, err := os.ReadFile(output.Name())
			require.NoError(t, err)
			require.Contains(t, string(data), "password-file-sql-ok")
			require.Regexp(t, `TLS_AES_|ECDHE-`, string(data))
			if password != "" {
				require.NotContains(t, string(data)+h.IOStreams.Out.(*bytes.Buffer).String()+h.IOStreams.Err.(*bytes.Buffer).String(), password)
			}
		})
	}
}
