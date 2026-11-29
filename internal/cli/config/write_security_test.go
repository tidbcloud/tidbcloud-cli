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
	"time"

	"github.com/tidbcloud/tidbcloud-cli/internal"
	"github.com/tidbcloud/tidbcloud-cli/internal/config"
	"github.com/tidbcloud/tidbcloud-cli/internal/config/store"
	"github.com/tidbcloud/tidbcloud-cli/internal/iostream"

	"github.com/pelletier/go-toml"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"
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
			args := scenario.args
			if scenario.name != "switch profile" {
				args = append(args, "--insecure-storage")
			}
			cmd.SetArgs(args)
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
	cmd.SetArgs([]string{"private-key", "new-private", "--insecure-storage"})
	require.NoError(t, cmd.Execute())
	persisted, err := toml.LoadFile(path)
	require.NoError(t, err)
	require.False(t, persisted.Has("TeSt"), "must not create a second profile with different case")
	require.Equal(t, "new-private", persisted.Get("test.private-key"))
	require.Equal(t, "public", persisted.Get("test.public-key"))
}

func TestDeleteLegacyMixedCaseKeyring(t *testing.T) {
	if err := store.AssertKeyringSupported(); err != nil {
		t.Skip("OS Keyring prerequisites unavailable")
	}
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	viper.Reset()
	t.Cleanup(viper.Reset)
	path := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(path, []byte("current-profile = \"TeSt\"\n[test]\npublic-key = \"public\"\n"), 0600))
	viper.SetConfigFile(path)
	require.NoError(t, viper.ReadInConfig())
	config.SetActiveProfile("TeSt")
	require.NoError(t, config.SaveAccessToken(time.Now().Add(time.Hour), "Bearer", "old-token", false))
	h := &internal.Helper{IOStreams: iostream.Test()}
	cmd := DeleteCmd(h)
	cmd.SetArgs([]string{"TeSt", "--force"})
	require.NoError(t, cmd.Execute())
	_, err := store.Get("TeSt")
	require.ErrorIs(t, err, keyring.ErrNotFound, "deleted profile must have no remaining credential")
}

func TestDeleteInactiveMixedCaseKeyring(t *testing.T) {
	if err := store.AssertKeyringSupported(); err != nil {
		t.Skip("OS Keyring prerequisites unavailable")
	}
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	viper.Reset()
	t.Cleanup(viper.Reset)
	path := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(path, []byte("current-profile = \"other\"\n[test]\npublic-key = \"public\"\n[other]\npublic-key = \"other-public\"\n"), 0600))
	viper.SetConfigFile(path)
	require.NoError(t, viper.ReadInConfig())
	config.SetActiveProfile("other")
	require.NoError(t, store.Set("TeSt", "legacy-token"))
	require.NoError(t, store.Set("other", "other-token"))
	h := &internal.Helper{IOStreams: iostream.Test()}
	cmd := DeleteCmd(h)
	cmd.SetArgs([]string{"TeSt", "--force"})
	require.NoError(t, cmd.Execute())
	_, err := store.Get("TeSt")
	require.ErrorIs(t, err, keyring.ErrNotFound)
	other, err := store.Get("other")
	require.NoError(t, err)
	require.Equal(t, "other-token", other)
}

func TestDeleteLegacyProfileAfterSwitchingAway(t *testing.T) {
	if err := store.AssertKeyringSupported(); err != nil {
		t.Skip("OS Keyring prerequisites unavailable")
	}
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	viper.Reset()
	t.Cleanup(viper.Reset)
	path := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(path, []byte("current-profile = \"TeSt\"\n[test]\npublic-key = \"public\"\n[other]\npublic-key = \"other-public\"\n"), 0600))
	viper.SetConfigFile(path)
	require.NoError(t, viper.ReadInConfig())
	config.SetActiveProfile("TeSt")
	require.NoError(t, store.Set("TeSt", "legacy-token"))
	viper.Set("test.token-type", "Bearer")
	require.NoError(t, viper.WriteConfig())
	h := &internal.Helper{IOStreams: iostream.Test()}
	require.NoError(t, SetProfile(h.IOStreams.Out, "other"))
	config.SetActiveProfile("other")
	cmd := DeleteCmd(h)
	cmd.SetArgs([]string{"test", "--force"})
	require.NoError(t, cmd.Execute())
	_, err := store.Get("TeSt")
	require.ErrorIs(t, err, keyring.ErrNotFound)
}

func TestDeleteUnicodeProfilesStayDistinct(t *testing.T) {
	if err := store.AssertKeyringSupported(); err != nil {
		t.Skip("OS Keyring prerequisites unavailable")
	}
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	viper.Reset()
	t.Cleanup(viper.Reset)
	path := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(path, []byte("current-profile = \"ς\"\n[\"σ\"]\npublic-key = \"sigma\"\n[\"ς\"]\npublic-key = \"final-sigma\"\n"), 0600))
	viper.SetConfigFile(path)
	require.NoError(t, viper.ReadInConfig())
	config.SetActiveProfile("ς")
	for _, name := range []string{"σ", "ς"} {
		require.NoError(t, store.Set(name, name+"-token"))
		require.NoError(t, store.SetPrivateKey(name, name+"-private"))
	}
	h := &internal.Helper{IOStreams: iostream.Test()}
	cmd := DeleteCmd(h)
	cmd.SetArgs([]string{"σ", "--force"})
	require.NoError(t, cmd.Execute())
	other, err := store.Get("ς")
	require.NoError(t, err)
	require.Equal(t, "ς-token", other)
	other, err = store.GetPrivateKey("ς")
	require.NoError(t, err)
	require.Equal(t, "ς-private", other)
	require.Equal(t, "ς", viper.GetString("current-profile"))
	require.True(t, viper.IsSet("ς"))
	require.False(t, viper.IsSet("σ"))
}
