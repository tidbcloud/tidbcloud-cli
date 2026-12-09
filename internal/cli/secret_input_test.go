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
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
	"github.com/tidbcloud/tidbcloud-cli/internal"
	"github.com/tidbcloud/tidbcloud-cli/internal/cli/nextgen"
	"github.com/tidbcloud/tidbcloud-cli/internal/cli/serverless"
	"github.com/tidbcloud/tidbcloud-cli/internal/cli/serverless/branch"
	"github.com/tidbcloud/tidbcloud-cli/internal/iostream"
	"github.com/tidbcloud/tidbcloud-cli/internal/service/cloud"
)

func TestShellPasswordSources(t *testing.T) {
	for _, name := range []string{"serverless", "branch", "premium", "essential-v2", "essential"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "password")
			require.NoError(t, os.WriteFile(path, []byte("test-file-secret\r\n"), 0600))
			ids := []string{"-c", "cluster-1"}
			if name == "branch" {
				ids = append(ids, "-b", "branch-1")
			}
			emptyIDs := append([]string{}, ids...)
			emptyIDs[1] = ""
			for _, tc := range []struct {
				name                   string
				args                   []string
				want                   string
				clientCalled, terminal bool
			}{
				{name: "empty branch ID", args: []string{"-c", "cluster-1", "-b", "", "--password-file", path}, want: "required flag"},
				{name: "empty cluster ID", args: append(emptyIDs, "--password-file", path), want: "required flag"},
				{name: "missing IDs", args: []string{"--password-file", path}, want: "required flag"},
				{name: "conflict", args: append(append([]string{}, ids...), "--password", "test-argv-secret", "--password-file", path), want: "if any flags"},
				{name: "missing file", args: append(append([]string{}, ids...), "--password-file", path+"-missing"), want: "password file"},
				{name: "directory", args: append(append([]string{}, ids...), "--password-file", filepath.Dir(path)), want: "regular file"},
				{name: "file accepts piped SQL", args: append(append([]string{}, ids...), "--password-file", path), want: "client sentinel", clientCalled: true},
				{name: "legacy", args: append(append([]string{}, ids...), "--password", "test-argv-secret"), want: "client sentinel", clientCalled: true, terminal: true},
				{name: "legacy terminal check", args: append(append([]string{}, ids...), "--password", "test-argv-secret"), want: "stdout is not a terminal"},
			} {
				if tc.name == "empty branch ID" && name != "branch" {
					continue
				}
				t.Run(tc.name, func(t *testing.T) {
					called := false
					h := &internal.Helper{IOStreams: iostream.Test()}
					h.IOStreams.CanPrompt = tc.terminal
					h.Client = func() (cloud.TiDBCloudClient, error) { called = true; return nil, errors.New("client sentinel") }
					h.NextGenClient = func() (cloud.NextGenClient, error) { called = true; return nil, errors.New("client sentinel") }
					var cmd *cobra.Command
					switch name {
					case "serverless":
						cmd = serverless.ShellCmd(h)
					case "branch":
						cmd = branch.ShellCmd(h)
					default:
						root := &cobra.Command{Use: "ticloud"}
						root.AddCommand(nextgen.PremiumCmd(h), nextgen.EssentialCmd(h))
						var err error
						cmd, _, err = root.Find([]string{name, "shell"})
						require.NoError(t, err)
					}
					cmd.SilenceUsage, cmd.SilenceErrors = true, true
					cmd.SetOut(h.IOStreams.Out)
					cmd.SetErr(h.IOStreams.Err)
					// Execute a standalone command to bypass root authentication setup.
					if cmd.HasParent() {
						cmd.Parent().RemoveCommand(cmd)
					}
					args := append([]string{}, tc.args...)

					cmd.SetArgs(args)
					err := cmd.Execute()
					require.ErrorContains(t, err, tc.want)
					require.Equal(t, tc.clientCalled, called)
					output := h.IOStreams.Out.(*bytes.Buffer).String() + h.IOStreams.Err.(*bytes.Buffer).String() + err.Error()
					require.NotContains(t, output, "test-file-secret")
					require.NotContains(t, output, "test-argv-secret")
				})
			}
		})
	}
}
