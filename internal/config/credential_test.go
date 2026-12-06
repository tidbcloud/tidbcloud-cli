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
	"time"

	"github.com/tidbcloud/tidbcloud-cli/internal/config/store"

	"github.com/pelletier/go-toml"
	"github.com/spf13/afero"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"
)

func TestSaveAccessTokenKeepsOldConfigWhenKeyringFails(t *testing.T) {
	if err := store.AssertKeyringSupported(); err != nil {
		t.Skip("OS Keyring prerequisites unavailable")
	}
	keyring.MockInitWithError(errors.New("keyring locked"))
	t.Cleanup(keyring.MockInit)
	viper.Reset()
	t.Cleanup(viper.Reset)
	path := filepath.Join(t.TempDir(), "config.toml")
	before := []byte("current-profile = \"test\"\n[test]\naccess-token = \"old-token\"\ntoken-type = \"Bearer\"\n")
	require.NoError(t, os.WriteFile(path, before, 0600))
	viper.SetConfigFile(path)
	require.NoError(t, viper.ReadInConfig())
	SetActiveProfile("test")
	err := SaveAccessToken(time.Now().Add(time.Hour), "Bearer", "new-token", false)
	require.Error(t, err)
	after, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	require.Equal(t, before, after)
	require.Equal(t, "old-token", viper.GetString("test.access-token"))
}

func TestChangeTokenRestoresOldDataOnFailure(t *testing.T) {
	for _, scenario := range []string{"replace keyring", "plaintext to keyring", "keyring to plaintext", "delete profile", "set fails after mutation", "delete fails after mutation", "cannot read old credential", "rollback fails"} {
		t.Run(scenario, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			path := filepath.Join(t.TempDir(), "config.toml")
			before := []byte("current-profile = \"test\"\n[test]\naccess-token = \"old-plaintext\"\ntoken-type = \"OldType\"\n[other]\nprivate-key = \"other-private\"\n")
			require.NoError(t, os.WriteFile(path, before, 0600))
			viper.SetConfigFile(path)
			require.NoError(t, viper.ReadInConfig())
			tree, err := toml.TreeFromMap(viper.AllSettings())
			require.NoError(t, err)
			tree.SetPath([]string{"test", "token-type"}, "NewType")
			current := "old-keyring"
			if scenario == "plaintext to keyring" {
				current = ""
			}
			originalToken := current
			newToken := "new-token"
			next := &newToken
			if scenario == "keyring to plaintext" || scenario == "delete profile" || scenario == "delete fails after mutation" {
				next = nil
			}
			backendErr := errors.New("backend failed")
			rollbackErr := errors.New("rollback denied")
			tokens := tokenStore{
				get: func(profile string) (string, error) {
					require.Equal(t, "test", profile)
					if scenario == "cannot read old credential" {
						return "", backendErr
					}
					if current == "" {
						return "", keyring.ErrNotFound
					}
					return current, nil
				},
				set: func(profile, token string) error {
					require.Equal(t, "test", profile)
					if scenario == "rollback fails" && token == "old-keyring" {
						return rollbackErr
					}
					current = token
					if scenario == "set fails after mutation" && token == newToken {
						return backendErr
					}
					return nil
				},
				remove: func(profile string) error {
					require.Equal(t, "test", profile)
					current = ""
					if scenario == "delete fails after mutation" {
						return backendErr
					}
					return nil
				},
			}
			_, err = changeToken("test", next, next == nil, tree, tokens, func(tree *toml.Tree) error {
				data, err := tree.ToTomlString()
				require.NoError(t, err)
				return writeConfigFile(failingConfigFS{Fs: afero.NewOsFs(), fail: "rename"}, path, []byte(data))
			})
			require.Error(t, err)
			if scenario == "rollback fails" {
				require.ErrorIs(t, err, rollbackErr)
				require.ErrorContains(t, err, "restore")
			} else {
				require.Equal(t, originalToken, current, "failure must preserve the previous Keyring credential")
			}
			after, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Equal(t, before, after)
			require.Equal(t, "old-plaintext", viper.GetString("test.access-token"))
			require.Equal(t, "OldType", viper.GetString("test.token-type"))
			require.Equal(t, "other-private", viper.GetString("other.private-key"))
		})
	}
}

func TestChangeTokenUnsupportedKeyringCompatibility(t *testing.T) {
	for _, allow := range []bool{false, true} {
		t.Run(map[bool]string{false: "secure storage fails without changing config", true: "explicit plaintext storage still works"}[allow], func(t *testing.T) {
			tree, err := toml.Load("[test]\naccess-token = \"new-token\"\n")
			require.NoError(t, err)
			writes := 0
			unsupported, err := changeToken("test", nil, allow, tree, tokenStore{
				get:    func(string) (string, error) { return "", store.ErrNotSupported },
				set:    func(string, string) error { t.Fatal("must not change unsupported Keyring"); return nil },
				remove: func(string) error { t.Fatal("must not change unsupported Keyring"); return nil },
			}, func(*toml.Tree) error { writes++; return nil })
			if allow {
				require.NoError(t, err)
				require.True(t, unsupported)
				require.Equal(t, 1, writes)
			} else {
				require.ErrorIs(t, err, store.ErrNotSupported)
				require.Zero(t, writes)
			}
		})
	}
}

func TestSaveAccessTokenUpdatesOnlyReceiverAndClearsOldStorage(t *testing.T) {
	if err := store.AssertKeyringSupported(); err != nil {
		t.Skip("OS Keyring prerequisites unavailable")
	}
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	viper.Reset()
	t.Cleanup(viper.Reset)
	path := filepath.Join(t.TempDir(), "config.toml")
	const name = "TaRgEt'PrOfIlE"
	before := []byte("current-profile = \"active\"\n[active]\naccess-token = \"active-token\"\n[\"target'profile\"]\naccess-token = \"old-plaintext\"\nprivate-key = \"private\"\n")
	require.NoError(t, os.WriteFile(path, before, 0600))
	viper.SetConfigFile(path)
	require.NoError(t, viper.ReadInConfig())
	SetActiveProfile("active")
	// Overrides from earlier operations must not resurrect the old plaintext token.
	viper.Set(name+".access-token", "old-plaintext")
	p := &Profile{name: name}
	expiration := time.Now().Add(time.Hour).Truncate(time.Second)
	require.NoError(t, p.SaveAccessToken(expiration, "Bearer", "new-keyring", false))
	persistedTree, err := toml.LoadFile(path)
	require.NoError(t, err)
	require.True(t, persistedTree.Has("target'profile"))
	require.False(t, persistedTree.Has("TaRgEt'PrOfIlE"), "writes must keep the existing case-insensitive profile identity")
	require.Equal(t, "active-token", viper.GetString("active.access-token"))
	require.Equal(t, "active", viper.GetString("current-profile"))
	require.Empty(t, viper.GetString(name+".access-token"))
	token, err := p.GetAccessToken()
	require.NoError(t, err)
	require.Equal(t, "new-keyring", token)
	require.Equal(t, expiration.Unix(), viper.GetTime(name+".token-expired-at").Unix())
	require.NoError(t, p.SaveAccessToken(expiration, "Bearer", "new-plaintext", true))
	_, err = store.Get(name)
	require.ErrorIs(t, err, keyring.ErrNotFound)
	token, err = p.GetAccessToken()
	require.NoError(t, err)
	require.Equal(t, "new-plaintext", token)
	require.NoError(t, p.DeleteAccessToken())
	require.Empty(t, viper.GetString(name+".access-token"))
	require.Empty(t, viper.GetString(name+".token-type"))
	require.False(t, viper.IsSet(name+".token-expired-at"))
	require.Equal(t, "private", viper.GetString(name+".private-key"))
	require.Equal(t, "active-token", viper.GetString("active.access-token"))
	persisted, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NotContains(t, string(persisted), "old-plaintext")
	require.NotContains(t, string(persisted), "new-keyring")
	require.NotContains(t, string(persisted), "new-plaintext")
}

func TestCredentialOperationsRestoreKeyringWhenConfigCommitFails(t *testing.T) {
	if err := store.AssertKeyringSupported(); err != nil {
		t.Skip("OS Keyring prerequisites unavailable")
	}
	for _, scenario := range []string{"save secure", "save plaintext", "logout", "delete profile"} {
		t.Run(scenario, func(t *testing.T) {
			keyring.MockInit()
			t.Cleanup(keyring.MockInit)
			viper.Reset()
			t.Cleanup(viper.Reset)
			path := filepath.Join(t.TempDir(), "config.toml")
			before := []byte("current-profile = \"TeSt\"\n[test]\naccess-token = \"old-plaintext\"\ntoken-type = \"OldType\"\n[other]\nprivate-key = \"other-private\"\n")
			require.NoError(t, os.WriteFile(path, before, 0600))
			viper.SetConfigFile(path)
			require.NoError(t, viper.ReadInConfig())
			require.NoError(t, store.Set("test", "old-keyring"))
			require.NoError(t, store.Set("TeSt", "old-legacy-keyring"))
			require.NoError(t, store.Set("other", "other-token"))
			require.NoError(t, os.Chmod(path, 0400))
			t.Cleanup(func() { _ = os.Chmod(path, 0600) })
			p := &Profile{name: "test"}
			act := func() error {
				switch scenario {
				case "save secure", "save plaintext":
					return p.SaveAccessToken(time.Now().Add(time.Hour), "NewType", "new-token", scenario == "save plaintext")
				case "logout":
					return p.DeleteAccessToken()
				case "delete profile":
					tree, loadErr := toml.TreeFromMap(viper.AllSettings())
					require.NoError(t, loadErr)
					require.NoError(t, tree.Delete("test"))
					_, err := DeleteProfile("test", tree)
					return err
				}
				panic("unexpected credential operation")
			}
			err := act()
			require.ErrorIs(t, err, os.ErrPermission)
			token, err := store.Get("test")
			require.NoError(t, err)
			require.Equal(t, "old-keyring", token)
			legacy, err := store.Get("TeSt")
			require.NoError(t, err)
			require.Equal(t, "old-legacy-keyring", legacy)
			require.Equal(t, "old-plaintext", viper.GetString("test.access-token"))
			require.Equal(t, "OldType", viper.GetString("test.token-type"))
			after, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Equal(t, before, after)
			require.False(t, viper.IsSet("test.token-keyring-account"))
			require.Equal(t, "TeSt", viper.GetString("current-profile"))

			// A retry must succeed using the restored exact account and remove
			// its aliases, rather than selecting the older credential.
			require.NoError(t, os.Chmod(path, 0600))
			require.NoError(t, act())
			_, err = store.Get("TeSt")
			require.ErrorIs(t, err, keyring.ErrNotFound)
			token, err = store.Get("test")
			if scenario == "save secure" {
				require.NoError(t, err)
				require.Equal(t, "new-token", token)
				require.Equal(t, "test", viper.GetString("test.token-keyring-account"))
			} else {
				require.ErrorIs(t, err, keyring.ErrNotFound)
			}
			other, err := store.Get("other")
			require.NoError(t, err)
			require.Equal(t, "other-token", other)
			require.Equal(t, "other-private", viper.GetString("other.private-key"))
		})
	}
}
