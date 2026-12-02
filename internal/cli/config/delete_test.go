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
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tidbcloud/tidbcloud-cli/internal"
	"github.com/tidbcloud/tidbcloud-cli/internal/config"
	"github.com/tidbcloud/tidbcloud-cli/internal/config/store"
	"github.com/tidbcloud/tidbcloud-cli/internal/iostream"
	"github.com/tidbcloud/tidbcloud-cli/internal/util"

	"github.com/pelletier/go-toml"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"github.com/zalando/go-keyring"
)

type DeleteConfigSuite struct {
	suite.Suite
	h *internal.Helper
}

func (suite *DeleteConfigSuite) SetupTest() {
	if err := os.Setenv("NO_COLOR", "true"); err != nil {
		suite.T().Error(err)
	}

	viper.Reset()
	viper.AddConfigPath(".")
	viper.SetConfigType("toml")
	viper.SetConfigName(".tidbcloud-cli")
	_ = viper.SafeWriteConfig()
	suite.h = &internal.Helper{
		IOStreams: iostream.Test(),
	}

	profile := "test"
	publicKey := "SDIWODIJQNDKJQW"
	privateKey := "SDWIOUEOSDSDC"

	viper.Set("test.public-key", publicKey)
	viper.Set("test.private-key", privateKey)
	viper.Set("current-profile", profile)
	err := viper.WriteConfig()
	if err != nil {
		suite.T().Error(err)
	}
}

func (suite *DeleteConfigSuite) TearDownTest() {
	err := util.RemoveFile(".tidbcloud-cli.toml")
	if err != nil {
		suite.T().Error(err)
	}
}

func (suite *DeleteConfigSuite) TestDeleteConfigArgs() {
	assert := require.New(suite.T())

	tests := []struct {
		name         string
		args         []string
		err          error
		stdoutString string
		stderrString string
	}{
		{
			name:         "delete config",
			args:         []string{"test", "--force"},
			stdoutString: "Profile test deleted successfully\n",
		},
		{
			name: "delete config without force",
			args: []string{"test"},
			err:  fmt.Errorf("the terminal doesn't support prompt, please run with --force to delete the profile"),
		},
		{
			name: "delete config with no args",
			args: []string{"--force"},
			err:  fmt.Errorf("accepts 1 arg(s), received 0"),
		},
		{
			name: "delete config with non-existed profile",
			args: []string{"test1", "--force"},
			err:  fmt.Errorf("profile `test1` does not exist"),
		},
	}

	for _, tt := range tests {
		suite.T().Run(tt.name, func(t *testing.T) {
			err := viper.ReadInConfig()
			assert.Nil(err)

			cmd := deleteCmd(suite.h, func(_ string, tree *toml.Tree) (bool, error) { return false, config.WriteConfig(tree) })
			suite.h.IOStreams.Out.(*bytes.Buffer).Reset()
			suite.h.IOStreams.Err.(*bytes.Buffer).Reset()
			cmd.SetArgs(tt.args)
			err = cmd.Execute()
			assert.Equal(tt.err, err)

			assert.Equal(tt.stdoutString, suite.h.IOStreams.Out.(*bytes.Buffer).String())
			assert.Equal(tt.stderrString, suite.h.IOStreams.Err.(*bytes.Buffer).String())
			if err == nil {
				viper.Reset()
				viper.AddConfigPath(".")
				viper.SetConfigType("toml")
				viper.SetConfigName(".tidbcloud-cli")
				err := viper.ReadInConfig()
				assert.Nil(err)
				assert.Equal("", viper.GetString("current-profile"))
				assert.Equal("", viper.GetString(tt.args[0]+".public-key"))
				assert.Equal("", viper.GetString(tt.args[0]+".private-key"))
				assert.Equal("", viper.GetString(tt.args[0]))
			}
		})
	}
}

func (suite *DeleteConfigSuite) TestDeleteConfigWithActiveProfile() {
	assert := require.New(suite.T())
	newProfile := "newTest"
	publicKey := "SDIWODIJQNDKJQW"
	privateKey := "SDWIOUEOSDSDC"

	viper.Set("newTest.public-key", publicKey)
	viper.Set("newTest.private-key", privateKey)
	viper.Set("current-profile", newProfile)

	err := viper.WriteConfig()
	if err != nil {
		suite.T().Error(err)
	}

	tests := []struct {
		name         string
		args         []string
		err          error
		stdoutString string
		stderrString string
	}{
		{
			name:         "delete active profile",
			args:         []string{"newtest", "--force"},
			stdoutString: "Profile newtest deleted successfully\n",
		},
	}

	for _, tt := range tests {
		suite.T().Run(tt.name, func(t *testing.T) {
			cmd := deleteCmd(suite.h, func(_ string, tree *toml.Tree) (bool, error) { return false, config.WriteConfig(tree) })
			suite.h.IOStreams.Out.(*bytes.Buffer).Reset()
			suite.h.IOStreams.Err.(*bytes.Buffer).Reset()
			cmd.SetArgs(tt.args)
			err = cmd.Execute()
			assert.Equal(tt.err, err)

			assert.Equal(tt.stdoutString, suite.h.IOStreams.Out.(*bytes.Buffer).String())
			assert.Equal(tt.stderrString, suite.h.IOStreams.Err.(*bytes.Buffer).String())

			viper.Reset()
			viper.AddConfigPath(".")
			viper.SetConfigType("toml")
			viper.SetConfigName(".tidbcloud-cli")
			err = viper.ReadInConfig()
			assert.Nil(err)
			assert.Equal("test", viper.GetString("current-profile"))
			assert.Equal("", viper.GetString(tt.args[0]+".public-key"))
			assert.Equal("", viper.GetString(tt.args[0]+".private-key"))
			assert.Equal("", viper.GetString(tt.args[0]))
		})
	}
}

func (suite *DeleteConfigSuite) TestDeleteConfigWithSpecialCharactersSingleQuote() {
	assert := require.New(suite.T())
	newProfile := "'~`!'@#$%^&*()_+-={}[]\\|;:,<>/?'"
	publicKey := "SDIWODIJQNDKJQW"
	privateKey := "SDWIOUEOSDSDC"

	viper.Set(fmt.Sprintf("%s.public-key", newProfile), publicKey)
	viper.Set(fmt.Sprintf("%s.private-key", newProfile), privateKey)
	viper.Set("current-profile", newProfile)

	err := viper.WriteConfig()
	if err != nil {
		suite.T().Error(err)
	}

	tests := []struct {
		name         string
		args         []string
		err          error
		stdoutString string
		stderrString string
	}{
		{
			name:         "delete active profile",
			args:         []string{newProfile, "--force"},
			stdoutString: "Profile '~`!'@#$%^&*()_+-={}[]\\|;:,<>/?' deleted successfully\n",
		},
	}

	for _, tt := range tests {
		suite.T().Run(tt.name, func(t *testing.T) {
			cmd := deleteCmd(suite.h, func(_ string, tree *toml.Tree) (bool, error) { return false, config.WriteConfig(tree) })
			suite.h.IOStreams.Out.(*bytes.Buffer).Reset()
			suite.h.IOStreams.Err.(*bytes.Buffer).Reset()
			cmd.SetArgs(tt.args)
			err = cmd.Execute()
			assert.Equal(tt.err, err)

			assert.Equal(tt.stdoutString, suite.h.IOStreams.Out.(*bytes.Buffer).String())
			assert.Equal(tt.stderrString, suite.h.IOStreams.Err.(*bytes.Buffer).String())

			viper.Reset()
			viper.AddConfigPath(".")
			viper.SetConfigType("toml")
			viper.SetConfigName(".tidbcloud-cli")
			err = viper.ReadInConfig()
			assert.Nil(err)
			assert.Equal("test", viper.GetString("current-profile"))
			assert.Equal("", viper.GetString(tt.args[0]+".public-key"))
			assert.Equal("", viper.GetString(tt.args[0]+".private-key"))
			assert.Equal("", viper.GetString(tt.args[0]))
		})
	}
}

func (suite *DeleteConfigSuite) TestDeleteConfigWithSpecialCharactersDoubleQuote() {
	assert := require.New(suite.T())
	newProfile := "\"~`!\"@#$%^&*()_+-={}[]\\|;:,<>/?\""
	publicKey := "SDIWODIJQNDKJQW"
	privateKey := "SDWIOUEOSDSDC"

	viper.Set(fmt.Sprintf("%s.public-key", newProfile), publicKey)
	viper.Set(fmt.Sprintf("%s.private-key", newProfile), privateKey)
	viper.Set("current-profile", newProfile)

	err := viper.WriteConfig()
	if err != nil {
		suite.T().Error(err)
	}

	tests := []struct {
		name         string
		args         []string
		err          error
		stdoutString string
		stderrString string
	}{
		{
			name:         "delete active profile",
			args:         []string{newProfile, "--force"},
			stdoutString: "Profile \"~`!\"@#$%^&*()_+-={}[]\\|;:,<>/?\" deleted successfully\n",
		},
	}

	for _, tt := range tests {
		suite.T().Run(tt.name, func(t *testing.T) {
			cmd := deleteCmd(suite.h, func(_ string, tree *toml.Tree) (bool, error) { return false, config.WriteConfig(tree) })
			suite.h.IOStreams.Out.(*bytes.Buffer).Reset()
			suite.h.IOStreams.Err.(*bytes.Buffer).Reset()
			cmd.SetArgs(tt.args)
			err = cmd.Execute()
			assert.Equal(tt.err, err)

			assert.Equal(tt.stdoutString, suite.h.IOStreams.Out.(*bytes.Buffer).String())
			assert.Equal(tt.stderrString, suite.h.IOStreams.Err.(*bytes.Buffer).String())

			viper.Reset()
			viper.AddConfigPath(".")
			viper.SetConfigType("toml")
			viper.SetConfigName(".tidbcloud-cli")
			err = viper.ReadInConfig()
			assert.Nil(err)
			assert.Equal("test", viper.GetString("current-profile"))
			assert.Equal("", viper.GetString(tt.args[0]+".public-key"))
			assert.Equal("", viper.GetString(tt.args[0]+".private-key"))
			assert.Equal("", viper.GetString(tt.args[0]))
		})
	}
}

func TestDeleteConfigSuite(t *testing.T) {
	suite.Run(t, new(DeleteConfigSuite))
}

// Use an injected deleter so these tests never access the user's real Keyring.
func TestDeleteProfileKeyring(t *testing.T) {
	cleanupErr := errors.New("keyring is locked")
	for _, tt := range []struct {
		name         string
		args         []string
		tokenPresent bool
		deleteErr    error
		wantErr      string
		wantWarning  bool
		wantCalls    int
	}{
		{name: "removes only the requested profile token", args: []string{"TeSt", "--force"}, tokenPresent: true, wantCalls: 1},
		{name: "missing token is harmless", args: []string{"test", "--force"}, wantCalls: 1},
		{name: "cleanup failure preserves profile", args: []string{"test", "--force"}, tokenPresent: true, deleteErr: cleanupErr, wantErr: "keyring is locked", wantCalls: 1},
		{name: "unsupported keyring warns without blocking configuration deletion", args: []string{"test", "--force"}, deleteErr: store.ErrNotSupported, wantWarning: true, wantCalls: 1},
		{name: "unknown profile does not clean keyring", args: []string{"missing", "--force"}, wantErr: "does not exist"},
		{name: "unconfirmed deletion does not clean keyring", args: []string{"test"}, wantErr: "doesn't support prompt"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			path := filepath.Join(t.TempDir(), "config.toml")
			before := []byte(`current-profile = "test"
[test]
public-key = "public"
private-key = "private"
[other]
public-key = "other-public"
`)
			require.NoError(t, os.WriteFile(path, before, 0600))
			viper.SetConfigFile(path)
			require.NoError(t, viper.ReadInConfig())
			h := &internal.Helper{IOStreams: iostream.Test()}
			tokens := map[string]string{"other": "other-token"}
			if tt.tokenPresent {
				tokens["test"] = "test-token"
			}
			calls := 0
			cmd := deleteCmd(h, func(profile string, tree *toml.Tree) (bool, error) {
				calls++
				require.Equal(t, tt.args[0], profile)
				profile = strings.ToLower(profile)
				// Cleanup must happen before the configuration file is changed.
				onDisk, err := os.ReadFile(path)
				require.NoError(t, err)
				require.Equal(t, before, onDisk)
				if errors.Is(tt.deleteErr, store.ErrNotSupported) {
					return true, config.WriteConfig(tree)
				}
				if tt.deleteErr != nil {
					return false, tt.deleteErr
				}
				// store.Delete treats an absent credential as success.
				delete(tokens, profile)
				return false, config.WriteConfig(tree)
			})
			cmd.SilenceErrors = true
			cmd.SilenceUsage = true
			cmd.SetArgs(tt.args)
			err := cmd.Execute()
			require.Equal(t, tt.wantCalls, calls)
			require.Equal(t, "other-token", tokens["other"])
			onDisk, readErr := os.ReadFile(path)
			require.NoError(t, readErr)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				require.Empty(t, h.IOStreams.Out.(*bytes.Buffer).String())
				require.Equal(t, before, onDisk)
				if tt.tokenPresent {
					require.Equal(t, "test-token", tokens["test"])
				}
				return
			}
			require.NoError(t, err)
			require.NotContains(t, tokens, "test")
			viper.Reset()
			viper.SetConfigFile(path)
			require.NoError(t, viper.ReadInConfig())
			require.False(t, viper.IsSet("test"))
			require.Equal(t, "other", viper.GetString("current-profile"))
			require.Equal(t, "other-public", viper.GetString("other.public-key"))
			require.Contains(t, h.IOStreams.Out.(*bytes.Buffer).String(), "Profile test deleted successfully")
			if tt.wantWarning {
				require.Contains(t, h.IOStreams.Err.(*bytes.Buffer).String(), "Keyring is not supported; stored credentials could not be removed")
			} else {
				require.Empty(t, h.IOStreams.Err.(*bytes.Buffer).String())
			}
		})
	}
}

// Exercise the public command with the store adapter and an in-memory Keyring.
func TestDeleteProfileKeyringStore(t *testing.T) {
	if err := store.AssertKeyringSupported(); err != nil {
		t.Skip("OS Keyring prerequisites unavailable; injected-deleter tests still cover command behavior")
	}
	for _, scenario := range []string{"present token", "absent token", "locked keyring"} {
		t.Run(scenario, func(t *testing.T) {
			keyring.MockInit()
			t.Cleanup(keyring.MockInit)
			viper.Reset()
			t.Cleanup(viper.Reset)
			path := filepath.Join(t.TempDir(), "config.toml")
			before := []byte("current-profile = \"other\"\n[test]\npublic-key = \"public\"\n[other]\npublic-key = \"other-public\"\n")
			require.NoError(t, os.WriteFile(path, before, 0600))
			viper.SetConfigFile(path)
			require.NoError(t, viper.ReadInConfig())
			require.NoError(t, store.Set("other", "other-token"))
			if scenario == "present token" {
				require.NoError(t, store.Set("test", "test-token"))
			}
			if scenario == "locked keyring" {
				keyring.MockInitWithError(errors.New("keyring is locked"))
			}
			h := &internal.Helper{IOStreams: iostream.Test()}
			cmd := DeleteCmd(h)
			cmd.SilenceErrors = true
			cmd.SilenceUsage = true
			cmd.SetArgs([]string{"TeSt", "--force"})
			err := cmd.Execute()
			if scenario == "locked keyring" {
				require.ErrorContains(t, err, "keyring is locked")
				onDisk, readErr := os.ReadFile(path)
				require.NoError(t, readErr)
				require.Equal(t, before, onDisk)
				require.Empty(t, h.IOStreams.Out.(*bytes.Buffer).String())
				return
			}
			require.NoError(t, err)
			_, err = store.Get("test")
			require.ErrorIs(t, err, keyring.ErrNotFound)
			otherToken, err := store.Get("other")
			require.NoError(t, err)
			require.Equal(t, "other-token", otherToken)
			viper.Reset()
			viper.SetConfigFile(path)
			require.NoError(t, viper.ReadInConfig())
			require.False(t, viper.IsSet("test"))
			require.Equal(t, "other", viper.GetString("current-profile"))
		})
	}
}
