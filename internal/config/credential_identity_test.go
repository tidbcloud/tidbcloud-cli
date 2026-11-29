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
	"testing"

	"github.com/tidbcloud/tidbcloud-cli/internal/config/store"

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
	for _, tc := range []struct {
		name, profile, marker, current, want string
	}{
		{name: "recorded account takes precedence", profile: "test", marker: "TeSt", current: "TEST", want: "TeSt"},
		{name: "legacy current profile spelling", profile: "test", current: "TeSt", want: "TeSt"},
		{name: "inactive profile keeps its own spelling", profile: "test", current: "Other", want: "test"},
		{name: "unrelated marker is ignored", profile: "test", marker: "other", current: "TeSt", want: "TeSt"},
		{name: "distinct Unicode marker is ignored", profile: "σ", marker: "ς", want: "σ"},
		{name: "distinct Unicode current profile is ignored", profile: "σ", current: "ς", want: "σ"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			viper.Set(tc.profile+".token-keyring-account", tc.marker)
			viper.Set("current-profile", tc.current)
			require.Equal(t, tc.want, oauthKeyringAccount(tc.profile))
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

	require.Equal(t, "TeSt", storedOAuthKeyringAccount("test"), "only ErrNotFound may change the selected account")
	p := &Profile{name: "test"}
	_, err := p.GetAccessToken()
	require.ErrorContains(t, err, "keyring locked")
}
