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
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/pelletier/go-toml"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
	"github.com/tidbcloud/tidbcloud-cli/internal/config/store"
	"github.com/zalando/go-keyring"
)

func TestPrivateKeyStorageTransitions(t *testing.T) {
	for _, scenario := range []string{"secure", "explicit plaintext", "clear", "unavailable", "unavailable plaintext", "set failure", "write failure"} {
		t.Run(scenario, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			path := filepath.Join(t.TempDir(), "config.toml")
			before := []byte("current-profile = \"test\"\n[test]\npublic-key = \"public\"\nprivate-key-in-keyring = true\n[other]\nprivate-key = \"other-private\"\n")
			require.NoError(t, os.WriteFile(path, before, 0600))
			viper.SetConfigFile(path)
			require.NoError(t, viper.ReadInConfig())
			tree, err := toml.TreeFromMap(viper.AllSettings())
			require.NoError(t, err)
			current := "old-key"
			backendErr := errors.New("keyring locked")
			keys := tokenStore{
				get: func(string) (string, error) {
					if scenario == "unavailable" || scenario == "unavailable plaintext" {
						return "", store.ErrNotSupported
					}
					return current, nil
				},
				set: func(_ string, value string) error {
					if scenario == "set failure" && value == "NEW_PRIVATE" {
						return backendErr
					}
					current = value
					return nil
				},
				remove: func(string) error { current = ""; return nil },
			}
			write := WriteConfig
			if scenario == "write failure" {
				write = func(*toml.Tree) error { return os.ErrPermission }
			}
			value := "NEW_PRIVATE"
			if scenario == "clear" {
				value = ""
			}
			err = savePrivateKey("TeSt", value, scenario == "explicit plaintext" || scenario == "unavailable plaintext", tree, keys, write)
			if scenario == "unavailable" || scenario == "unavailable plaintext" || scenario == "set failure" || scenario == "write failure" {
				require.Error(t, err)
				require.Equal(t, "old-key", current)
				after, readErr := os.ReadFile(path)
				require.NoError(t, readErr)
				require.Equal(t, before, after)
				require.True(t, viper.GetBool("test.private-key-in-keyring"))
				return
			}
			require.NoError(t, err)
			data, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Equal(t, "other-private", viper.GetString("other.private-key"))
			require.Equal(t, "public", viper.GetString("test.public-key"))
			switch scenario {
			case "secure":
				require.Equal(t, "NEW_PRIVATE", current)
				require.True(t, viper.GetBool("test.private-key-in-keyring"))
				require.NotContains(t, string(data), "NEW_PRIVATE")
				require.Empty(t, viper.GetString("test.private-key"))
			case "explicit plaintext":
				require.Empty(t, current)
				require.False(t, viper.GetBool("test.private-key-in-keyring"))
				key, err := (&Profile{name: "test"}).GetPrivateKey()
				require.NoError(t, err)
				require.Equal(t, "NEW_PRIVATE", key)
			case "clear":
				require.Empty(t, current)
				require.False(t, viper.IsSet("test.private-key"))
				require.False(t, viper.IsSet("test.private-key-in-keyring"))
			}
		})
	}
}

func TestPlaintextPrivateKeyRequiresNoKeyring(t *testing.T) {
	tree, err := toml.Load("[test]\nprivate-key = \"old-private\"\n")
	require.NoError(t, err)
	keys := tokenStore{get: func(string) (string, error) {
		t.Fatal("explicit legacy plaintext must not query Keyring")
		return "", nil
	}}
	var data string
	require.NoError(t, savePrivateKey("test", "new-private", true, tree, keys, func(tree *toml.Tree) error { data = tree.String(); return nil }))
	require.Contains(t, data, "new-private")
}

func TestDeleteProfileRestoresAllCredentialsOnCommitFailure(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("current-profile", "other")
	viper.Set("test.token-keyring-account", "TeSt")
	tree, err := toml.TreeFromMap(map[string]interface{}{})
	require.NoError(t, err)
	tokens := map[string]string{"test": "canonical-token", "TeSt": "legacy-token", "other": "other-token"}
	keys := map[string]string{"test": "private-key", "other": "other-private"}
	backend := func(values map[string]string) tokenStore {
		return tokenStore{
			get: func(name string) (string, error) {
				value, ok := values[name]
				if !ok {
					return "", keyring.ErrNotFound
				}
				return value, nil
			},
			set:    func(name, value string) error { values[name] = value; return nil },
			remove: func(name string) error { delete(values, name); return nil },
		}
	}
	_, err = deleteProfileCredentials("test", tree, backend(tokens), backend(keys), func(*toml.Tree) error { return os.ErrPermission })
	require.ErrorIs(t, err, os.ErrPermission)
	require.Equal(t, map[string]string{"test": "canonical-token", "TeSt": "legacy-token", "other": "other-token"}, tokens)
	require.Equal(t, map[string]string{"test": "private-key", "other": "other-private"}, keys)
	_, err = deleteProfileCredentials("test", tree, backend(tokens), backend(keys), func(*toml.Tree) error { return nil })
	require.NoError(t, err)
	require.Equal(t, map[string]string{"other": "other-token"}, tokens)
	require.Equal(t, map[string]string{"other": "other-private"}, keys)
}

func TestOAuthAccountMatchesViperIdentity(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("test.token-keyring-account", "TeSt")
	require.Equal(t, "TeSt", oauthKeyringAccount("test"))
	viper.Set("σ.token-keyring-account", "ς")
	require.Equal(t, "σ", oauthKeyringAccount("σ"), "distinct Unicode profile must not select another profile's credential")
}
