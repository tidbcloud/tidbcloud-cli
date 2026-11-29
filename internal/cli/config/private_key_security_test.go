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
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/pelletier/go-toml"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
	"github.com/tidbcloud/tidbcloud-cli/internal"
	"github.com/tidbcloud/tidbcloud-cli/internal/config"
	"github.com/tidbcloud/tidbcloud-cli/internal/config/store"
	"github.com/tidbcloud/tidbcloud-cli/internal/iostream"
	"github.com/zalando/go-keyring"
)

func TestSetPrivateKeyUsesKeyringByDefault(t *testing.T) {
	if err := store.AssertKeyringSupported(); err != nil {
		t.Skip("OS Keyring prerequisites unavailable")
	}
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	viper.Reset()
	t.Cleanup(viper.Reset)
	path := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(path, []byte("current-profile = \"test\"\n[test]\npublic-key = \"public\"\nprivate-key = \"old-private\"\n"), 0600))
	viper.SetConfigFile(path)
	require.NoError(t, viper.ReadInConfig())
	config.SetActiveProfile("test")
	h := &internal.Helper{IOStreams: iostream.Test()}
	cmd := SetCmd(h)
	cmd.SetArgs([]string{"private-key", "NEW_PRIVATE"})
	require.NoError(t, cmd.Execute())
	persisted, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NotContains(t, string(persisted), "NEW_PRIVATE")
	require.NotContains(t, string(persisted), "old-private")
	require.NotContains(t, h.IOStreams.Out.(*bytes.Buffer).String(), "NEW_PRIVATE")
}

func TestAPIPrivateKeyCommandLifecycle(t *testing.T) {
	if err := store.AssertKeyringSupported(); err != nil {
		t.Skip("OS Keyring prerequisites unavailable")
	}
	for _, scenario := range []string{"create", "migrate", "migrate other profile", "migrate mixed-case default", "update", "plaintext opt-in", "clear", "write failure", "locked keyring", "missing protected key"} {
		t.Run(scenario, func(t *testing.T) {
			keyring.MockInit()
			t.Cleanup(keyring.MockInit)
			viper.Reset()
			t.Cleanup(viper.Reset)
			path := filepath.Join(t.TempDir(), "config.toml")
			before := []byte("current-profile = \"test\"\n[test]\npublic-key = \"public\"\nprivate-key = \"LEGACY_PRIVATE\"\n[other]\nprivate-key = \"OTHER_PRIVATE\"\n")
			require.NoError(t, os.WriteFile(path, before, 0600))
			viper.SetConfigFile(path)
			require.NoError(t, viper.ReadInConfig())
			config.SetActiveProfile("test")
			require.NoError(t, store.Set("test", "OAUTH_TOKEN"))
			require.NoError(t, store.SetPrivateKey("unrelated", "UNRELATED_PRIVATE"))
			h := &internal.Helper{IOStreams: iostream.Test()}
			var cmd *cobra.Command
			var args []string
			expected := "NEW_PRIVATE"
			target := "test"
			switch scenario {
			case "create":
				cmd = CreateCmd(h)
				args = []string{"--profile-name", "new", "--public-key", "new-public", "--private-key", "NEW_PRIVATE"}
				target = "new"
			case "migrate mixed-case default":
				config.SetActiveProfile("TeSt")
				cmd = MigrateCmd(h)
				expected = "LEGACY_PRIVATE"
			case "migrate":
				cmd = MigrateCmd(h)
				expected = "LEGACY_PRIVATE"
			case "migrate other profile":
				cmd = MigrateCmd(h)
				args = []string{"OtHeR"}
				target = "other"
				expected = "OTHER_PRIVATE"
			case "locked keyring":
				keyring.MockInitWithError(fmt.Errorf("keyring locked"))
				cmd = SetCmd(h)
				args = []string{"private-key", "NEW_PRIVATE"}
			case "missing protected key":
				tree, err := toml.TreeFromMap(viper.AllSettings())
				require.NoError(t, err)
				tree.SetPath([]string{"test", "private-key-in-keyring"}, true)
				require.NoError(t, config.WriteConfig(tree))
				_, err = config.GetPrivateKey()
				require.ErrorIs(t, err, keyring.ErrNotFound)
				return
			default:
				cmd = SetCmd(h)
				args = []string{"private-key", "NEW_PRIVATE"}
			}
			if scenario == "plaintext opt-in" || scenario == "clear" {
				require.NoError(t, store.SetPrivateKey("test", "OLD_PROTECTED"))
				tree, err := toml.TreeFromMap(viper.AllSettings())
				require.NoError(t, err)
				tree.SetPath([]string{"test", "private-key-in-keyring"}, true)
				require.NoError(t, tree.DeletePath([]string{"test", "private-key"}))
				require.NoError(t, config.WriteConfig(tree))
			}
			if scenario == "plaintext opt-in" {
				args = append(args, "--insecure-storage")
			}
			if scenario == "clear" {
				args = []string{"private-key", ""}
			}
			if scenario == "write failure" {
				require.NoError(t, os.Chmod(path, 0400))
				t.Cleanup(func() { _ = os.Chmod(path, 0600) })
			}
			cmd.SilenceErrors = true
			cmd.SilenceUsage = true
			cmd.SetArgs(args)
			err := cmd.Execute()
			data, readErr := os.ReadFile(path)
			require.NoError(t, readErr)
			if scenario == "write failure" || scenario == "locked keyring" {
				require.Error(t, err)
				require.Equal(t, before, data)
				if scenario == "write failure" {
					_, err = store.GetPrivateKey("test")
					require.ErrorIs(t, err, keyring.ErrNotFound)
				}
				return
			}
			require.NoError(t, err)
			oauth, err := store.Get("test")
			require.NoError(t, err)
			require.Equal(t, "OAUTH_TOKEN", oauth)
			if scenario == "plaintext opt-in" {
				require.Contains(t, string(data), "NEW_PRIVATE")
				require.False(t, viper.GetBool("test.private-key-in-keyring"))
				_, err := store.GetPrivateKey("test")
				require.ErrorIs(t, err, keyring.ErrNotFound)
			} else if scenario == "clear" {
				require.Empty(t, viper.GetString("test.private-key"))
				_, err := store.GetPrivateKey("test")
				require.ErrorIs(t, err, keyring.ErrNotFound)
				require.False(t, viper.GetBool("test.private-key-in-keyring"))
			} else {
				require.NotContains(t, string(data), expected)
				stored, err := store.GetPrivateKey(target)
				require.NoError(t, err)
				require.Equal(t, expected, stored)
				require.True(t, viper.GetBool(target+".private-key-in-keyring"))
				config.SetActiveProfile(target)
				loaded, err := config.GetPrivateKey()
				require.NoError(t, err)
				require.Equal(t, expected, loaded)
				if scenario == "migrate" {
					require.NoError(t, MigrateCmd(h).Execute())
				}
				del := DeleteCmd(h)
				del.SetArgs([]string{target, "--force"})
				require.NoError(t, del.Execute())
				_, err = store.GetPrivateKey(target)
				require.ErrorIs(t, err, keyring.ErrNotFound)
				untouched, err := store.GetPrivateKey("unrelated")
				require.NoError(t, err)
				require.Equal(t, "UNRELATED_PRIVATE", untouched)
			}
			require.NotContains(t, h.IOStreams.Out.(*bytes.Buffer).String(), expected)
		})
	}
}
