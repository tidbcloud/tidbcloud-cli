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

package config

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/tidbcloud/tidbcloud-cli/internal"
	"github.com/tidbcloud/tidbcloud-cli/internal/config"
	"github.com/tidbcloud/tidbcloud-cli/internal/iostream"

	"github.com/pelletier/go-toml"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

func TestConfigCommandsKeepOldStateWhenWriteFails(t *testing.T) {
	for _, scenario := range []struct {
		name    string
		command func(*internal.Helper) *cobra.Command
		args    []string
	}{
		{name: "create", command: CreateCmd, args: []string{"--profile-name", "new-profile", "--public-key", "new-public", "--private-key", "new-private"}},
		{name: "set private key", command: SetCmd, args: []string{"private-key", "new-private"}},
		{name: "switch profile", command: UseCmd, args: []string{"other"}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			path := filepath.Join(t.TempDir(), "config.toml")
			before := []byte("current-profile = \"test\"\n[test]\nprivate-key = \"old-private\"\n[other]\npublic-key = \"other-public\"\n")
			require.NoError(t, os.WriteFile(path, before, 0600))
			viper.SetConfigFile(path)
			require.NoError(t, viper.ReadInConfig())
			config.SetActiveProfile("test")
			require.NoError(t, os.Chmod(path, 0400))
			t.Cleanup(func() { _ = os.Chmod(path, 0600) })
			h := &internal.Helper{IOStreams: iostream.Test()}
			cmd := scenario.command(h)
			cmd.SilenceErrors = true
			cmd.SilenceUsage = true
			cmd.SetArgs(scenario.args)
			require.Error(t, cmd.Execute())
			require.NotContains(t, h.IOStreams.Out.(*bytes.Buffer).String(), "successfully")
			after, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Equal(t, before, after)
			require.Equal(t, "old-private", viper.GetString("test.private-key"))
			require.Equal(t, "test", viper.GetString("current-profile"))
			require.False(t, viper.IsSet("new-profile"))
		})
	}
}

func TestSetPreservesCaseInsensitiveLegacyProfile(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	path := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(path, []byte("current-profile = \"TeSt\"\n[test]\npublic-key = \"public\"\nprivate-key = \"old-private\"\n"), 0600))
	viper.SetConfigFile(path)
	require.NoError(t, viper.ReadInConfig())
	config.SetActiveProfile("TeSt")
	h := &internal.Helper{IOStreams: iostream.Test()}
	cmd := SetCmd(h)
	cmd.SetArgs([]string{"private-key", "new-private"})
	require.NoError(t, cmd.Execute())
	persisted, err := toml.LoadFile(path)
	require.NoError(t, err)
	require.False(t, persisted.Has("TeSt"), "must not create a second profile with different case")
	require.Equal(t, "new-private", persisted.Get("test.private-key"))
	require.Equal(t, "public", persisted.Get("test.public-key"))
}
