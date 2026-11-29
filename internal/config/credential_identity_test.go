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
	"os"
	"testing"

	"github.com/pelletier/go-toml"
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

func TestOAuthAccountMatchesViperIdentity(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("test.token-keyring-account", "TeSt")
	require.Equal(t, "TeSt", oauthKeyringAccount("test"))
	viper.Set("σ.token-keyring-account", "ς")
	require.Equal(t, "σ", oauthKeyringAccount("σ"), "distinct Unicode profile must not select another profile's credential")
}
