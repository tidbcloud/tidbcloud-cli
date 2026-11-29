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
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tidbcloud/tidbcloud-cli/internal/config/store"

	"github.com/pelletier/go-toml"
	"github.com/spf13/afero"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"
)

func TestDeleteProfileRestoresAllCredentialsOnCommitFailure(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("current-profile", "other")
	viper.Set("test.token-keyring-account", "TeSt")
	tree, err := toml.TreeFromMap(map[string]interface{}{})
	require.NoError(t, err)
	tokens := map[string]string{"test": "canonical-token", "TeSt": "legacy-token", "other": "other-token"}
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
	_, err = deleteProfileCredentials("test", tree, backend(tokens), func(*toml.Tree) error { return os.ErrPermission })
	require.ErrorIs(t, err, os.ErrPermission)
	require.Equal(t, map[string]string{"test": "canonical-token", "TeSt": "legacy-token", "other": "other-token"}, tokens)
	_, err = deleteProfileCredentials("test", tree, backend(tokens), func(*toml.Tree) error { return nil })
	require.NoError(t, err)
	require.Equal(t, map[string]string{"other": "other-token"}, tokens)
}

func TestOAuthAccountsMatchViperIdentity(t *testing.T) {
	for _, tc := range []struct {
		name, profile, marker, current string
		want                           []string
	}{
		{name: "recorded account takes precedence", profile: "test", marker: "TeSt", current: "TEST", want: []string{"TeSt", "test", "TEST"}},
		{name: "selected account before legacy current profile", profile: "test", current: "TeSt", want: []string{"test", "TeSt"}},
		{name: "default profile preserves its own spelling", profile: "TeSt", current: "TeSt", want: []string{"TeSt", "test"}},
		{name: "inactive profile keeps its own spelling", profile: "test", current: "Other", want: []string{"test"}},
		{name: "unrelated marker is ignored", profile: "test", marker: "other", current: "TeSt", want: []string{"test", "TeSt"}},
		{name: "distinct Unicode marker is ignored", profile: "σ", marker: "ς", want: []string{"σ"}},
		{name: "distinct Unicode current profile is ignored", profile: "σ", current: "ς", want: []string{"σ"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			previous := activeProfile.name
			activeProfile.name = "unrelated"
			t.Cleanup(func() { activeProfile.name = previous })
			viper.Set(tc.profile+".token-keyring-account", tc.marker)
			viper.Set("current-profile", tc.current)
			require.Equal(t, tc.want, oauthKeyringAccounts(tc.profile))
		})
	}
}

func TestStoredOAuthAccountDoesNotFallbackOnBackendFailure(t *testing.T) {
	if err := store.AssertKeyringSupported(); err != nil {
		t.Skip("OS Keyring prerequisites unavailable")
	}
	keyring.MockInitWithError(errors.New("keyring locked"))
	t.Cleanup(keyring.MockInit)
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("current-profile", "TeSt")

	require.Equal(t, "test", storedOAuthKeyringAccount("test"), "only ErrNotFound may change the selected account")
	viper.Set("test.token-keyring-account", "TeSt")
	require.Equal(t, "TeSt", storedOAuthKeyringAccount("test"), "a recorded account takes precedence even on backend failure")
	p := &Profile{name: "test"}
	_, err := p.GetAccessToken()
	require.ErrorContains(t, err, "keyring locked")
}

func TestWriteConfigPreservesSelectedLegacyOAuthAccount(t *testing.T) {
	if err := store.AssertKeyringSupported(); err != nil {
		t.Skip("OS Keyring prerequisites unavailable")
	}
	for _, tc := range []struct {
		selected, account string
		both              bool
	}{
		{selected: "test", account: "test", both: true},
		{selected: "TeSt", account: "TeSt", both: true},
		{selected: "test", account: "TeSt"},
		{selected: "TeSt", account: "test"},
	} {
		t.Run(tc.selected+"/"+tc.account, func(t *testing.T) {
			keyring.MockInit()
			t.Cleanup(keyring.MockInit)
			viper.Reset()
			t.Cleanup(viper.Reset)
			previous := ActiveProfileName()
			t.Cleanup(func() { SetActiveProfile(previous) })
			path := filepath.Join(t.TempDir(), "config.toml")
			require.NoError(t, os.WriteFile(path, []byte("current-profile = \"TeSt\"\n[test]\ntoken-type = \"Bearer\"\n[other]\npublic-key = \"public\"\n"), 0600))
			viper.SetConfigFile(path)
			require.NoError(t, viper.ReadInConfig())
			require.NoError(t, store.Set(tc.account, tc.account+"-token"))
			if tc.both {
				require.NoError(t, store.Set("test", "test-token"))
				require.NoError(t, store.Set("TeSt", "TeSt-token"))
			}
			SetActiveProfile(tc.selected)
			require.NoError(t, UpdateConfig(func(tree *toml.Tree) { tree.Set("current-profile", "other") }))
			require.Equal(t, tc.account, viper.GetString("test.token-keyring-account"))
			SetActiveProfile("other")
			token, err := (&Profile{name: "test"}).GetAccessToken()
			require.NoError(t, err)
			require.Equal(t, tc.account+"-token", token)
		})
	}
}

func TestChangeProfileTokensPreservesCaseInsensitiveStore(t *testing.T) {
	for _, selected := range []string{"test", "TeSt"} {
		for _, outcome := range []string{"replace", "remove", "config failure", "set failure after mutation"} {
			t.Run(selected+"/"+outcome, func(t *testing.T) {
				viper.Reset()
				t.Cleanup(viper.Reset)
				viper.Set("current-profile", "TeSt")
				original := map[string]string{"test": "old-token", "other": "other-token"}
				values := maps.Clone(original)
				// Windows Credential Manager TargetName is case-insensitive:
				// https://learn.microsoft.com/en-us/windows/win32/api/wincred/ns-wincred-credentialw
				tokens := tokenStore{
					get: func(name string) (string, error) {
						if value, ok := values[strings.ToLower(name)]; ok {
							return value, nil
						}
						return "", keyring.ErrNotFound
					},
					set: func(name, value string) error {
						values[strings.ToLower(name)] = value
						if value == "new-token" && outcome == "set failure after mutation" {
							return os.ErrPermission
						}
						return nil
					},
					remove: func(name string) error { delete(values, strings.ToLower(name)); return nil },
				}
				tree, err := toml.TreeFromMap(viper.AllSettings())
				require.NoError(t, err)
				newToken := "new-token"
				next := &newToken
				if outcome == "remove" {
					next = nil
				}
				_, err = changeProfileTokens(selected, selected, next, next == nil, tree, tokens, func(*toml.Tree) error {
					if outcome == "config failure" {
						return os.ErrPermission
					}
					return nil
				})
				switch outcome {
				case "config failure", "set failure after mutation":
					require.ErrorIs(t, err, os.ErrPermission)
					require.Equal(t, original, values)
				case "replace":
					require.NoError(t, err)
					require.Equal(t, map[string]string{"test": "new-token", "other": "other-token"}, values)
				case "remove":
					require.NoError(t, err)
					require.Equal(t, map[string]string{"other": "other-token"}, values)
				}
			})
		}
	}
}

func TestLegacyAccountMigrationKeepsConfigOnLookupFailure(t *testing.T) {
	if err := store.AssertKeyringSupported(); err != nil {
		t.Skip("OS Keyring prerequisites unavailable")
	}
	for _, switching := range []bool{false, true} {
		t.Run(fmt.Sprintf("switch=%t", switching), func(t *testing.T) {
			keyring.MockInitWithError(errors.New("keyring locked"))
			t.Cleanup(keyring.MockInit)
			viper.Reset()
			t.Cleanup(viper.Reset)
			previous := activeProfile.name
			activeProfile.name = "test"
			t.Cleanup(func() { activeProfile.name = previous })
			path := filepath.Join(t.TempDir(), "config.toml")
			before := []byte("current-profile = \"TeSt\"\n[test]\ntoken-type = \"Bearer\"\n[other]\npublic-key = \"old\"\n")
			require.NoError(t, os.WriteFile(path, before, 0600))
			viper.SetConfigFile(path)
			require.NoError(t, viper.ReadInConfig())
			err := UpdateConfig(func(tree *toml.Tree) {
				if switching {
					tree.Set("current-profile", "other")
				}
				tree.SetPath([]string{"other", "public-key"}, "new")
			})
			if switching {
				require.ErrorContains(t, err, "keyring locked")
				after, readErr := os.ReadFile(path)
				require.NoError(t, readErr)
				require.Equal(t, before, after)
				require.Equal(t, "old", viper.GetString("other.public-key"))
			} else {
				require.NoError(t, err)
				require.Equal(t, "new", viper.GetString("other.public-key"))
			}
			require.Equal(t, "TeSt", viper.GetString("current-profile"))
			require.False(t, viper.IsSet("test.token-keyring-account"), "failed lookups must not guess an authoritative account")
		})
	}
}

func TestChangeProfileTokensRestoresBothAccountsOnFailure(t *testing.T) {
	for _, operation := range []string{"replace token", "remove tokens"} {
		for _, failure := range []string{"alias read", "alias removal after mutation", "config rename"} {
			t.Run(operation+"/"+failure, func(t *testing.T) {
				viper.Reset()
				t.Cleanup(viper.Reset)
				path := filepath.Join(t.TempDir(), "config.toml")
				before := []byte("current-profile = \"TeSt\"\n[test]\ntoken-type = \"OldType\"\n[other]\nprivate-key = \"other-private\"\n")
				require.NoError(t, os.WriteFile(path, before, 0600))
				viper.SetConfigFile(path)
				require.NoError(t, viper.ReadInConfig())
				tree, err := toml.TreeFromMap(viper.AllSettings())
				require.NoError(t, err)
				tree.SetPath([]string{"test", "token-type"}, "NewType")
				original := map[string]string{"test": "selected-token", "TeSt": "older-token", "other": "other-token"}
				values := maps.Clone(original)
				backendErr := errors.New("alias backend failure")
				tokens := tokenStore{
					get: func(name string) (string, error) {
						if name == "TeSt" && failure == "alias read" {
							return "", backendErr
						}
						if value, ok := values[name]; ok {
							return value, nil
						}
						return "", keyring.ErrNotFound
					},
					set: func(name, value string) error { values[name] = value; return nil },
					remove: func(name string) error {
						delete(values, name)
						if name == "TeSt" && failure == "alias removal after mutation" {
							return backendErr
						}
						return nil
					},
				}
				newToken := "new-token"
				next := &newToken
				if operation == "remove tokens" {
					next = nil
				}
				writes := 0
				_, err = changeProfileTokens("test", "test", next, next == nil, tree, tokens, func(tree *toml.Tree) error {
					writes++
					require.NotContains(t, values, "TeSt", "alias cleanup must precede the file commit")
					if next == nil {
						require.NotContains(t, values, "test")
					} else {
						require.Equal(t, "new-token", values["test"])
					}
					data, marshalErr := tree.ToTomlString()
					require.NoError(t, marshalErr)
					return writeConfigFile(failingConfigFS{Fs: afero.NewOsFs(), fail: "rename"}, path, []byte(data))
				})
				if failure == "config rename" {
					require.ErrorIs(t, err, errConfigIO)
					require.Equal(t, 1, writes)
				} else {
					require.ErrorIs(t, err, backendErr)
					require.Zero(t, writes)
				}
				require.Equal(t, original, values, "both exact accounts and other profiles must survive failure")
				after, err := os.ReadFile(path)
				require.NoError(t, err)
				require.Equal(t, before, after)
				require.Equal(t, "OldType", viper.GetString("test.token-type"))
				require.False(t, viper.IsSet("test.token-keyring-account"))
			})
		}
	}
}
