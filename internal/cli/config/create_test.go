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
	"runtime"
	"strings"
	"testing"

	"github.com/tidbcloud/tidbcloud-cli/internal"
	"github.com/tidbcloud/tidbcloud-cli/internal/iostream"
	"github.com/tidbcloud/tidbcloud-cli/internal/util"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

type CreateConfigSuite struct {
	suite.Suite
	h *internal.Helper
}

func (suite *CreateConfigSuite) SetupTest() {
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
}

func (suite *CreateConfigSuite) TearDownTest() {
	err := util.RemoveFile(".tidbcloud-cli.toml")
	if err != nil {
		suite.T().Error(err)
	}
}

func (suite *CreateConfigSuite) TestCreateConfigArgs() {
	assert := require.New(suite.T())
	profile := "test"
	publicKey := "SDIWODIJQNDKJQW"
	privateKey := "SDWIOUEOSDSDC"

	tests := []struct {
		name         string
		args         []string
		err          error
		stdoutString string
		stderrString string
	}{
		{
			name:         "create config",
			args:         []string{"--profile-name", profile, "--public-key", publicKey, "--private-key", privateKey},
			stdoutString: "Current profile has been changed to test",
		},
		{
			name:         "create config case-insensitive",
			args:         []string{"--profile-name", "teSt1", "--public-key", publicKey, "--private-key", privateKey},
			stdoutString: "Current profile has been changed to test1",
		},
		{
			name: "create config with 1 arg",
			args: []string{"arg1"},
			err:  fmt.Errorf(`unknown command "arg1" for "create"`),
		},
		{
			name:         "create config with special characters",
			args:         []string{"--profile-name", "~`!@#$%^&*()_+-={}[]\\|;:,<>/?", "--public-key", publicKey, "--private-key", privateKey},
			stdoutString: "Current profile has been changed to ~`!@#$%^&*()_+-={}[]\\|;:,<>/?",
		},
		{
			name:         "create config with special character '",
			args:         []string{"--profile-name", "'", "--public-key", publicKey, "--private-key", privateKey},
			stdoutString: "Current profile has been changed to '",
		},
		{
			name:         "create config with special character \"",
			args:         []string{"--profile-name", "\"", "--public-key", publicKey, "--private-key", privateKey},
			stdoutString: "Current profile has been changed to \"",
		},
		{
			name:         "create config with both \" and '",
			args:         []string{"--profile-name", "'\"", "--public-key", publicKey, "--private-key", privateKey},
			stdoutString: "Check the https://docs.pingcap.com/tidbcloud/api/v1beta#section/Authentication/API-Key-Management for more information about how to create API keys.",
			err:          fmt.Errorf("profile name cannot contain both single and double quotes"),
		}, {
			name:         "create config with invalid characters .",
			args:         []string{"--profile-name", ".", "--public-key", publicKey, "--private-key", privateKey},
			stdoutString: "Check the https://docs.pingcap.com/tidbcloud/api/v1beta#section/Authentication/API-Key-Management for more information about how to create API keys.",
			err:          fmt.Errorf("profile name cannot contain periods"),
		},
	}

	for _, tt := range tests {
		suite.T().Run(tt.name, func(t *testing.T) {
			err := viper.ReadInConfig()
			assert.Nil(err)

			cmd := CreateCmd(suite.h)
			suite.h.IOStreams.Out.(*bytes.Buffer).Reset()
			suite.h.IOStreams.Err.(*bytes.Buffer).Reset()
			cmd.SetArgs(tt.args)
			err = cmd.Execute()
			assert.Equal(tt.err, err)

			assert.Contains(suite.h.IOStreams.Out.(*bytes.Buffer).String(), tt.stdoutString)
			assert.Equal(tt.stderrString, suite.h.IOStreams.Err.(*bytes.Buffer).String())
		})
	}
}

func (suite *CreateConfigSuite) TestCreateConfigWithExistedProfile() {
	assert := require.New(suite.T())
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

	tests := []struct {
		name         string
		args         []string
		err          error
		stdoutString string
		stderrString string
	}{
		{
			name:         "create config with existed profile",
			args:         []string{"--profile-name", profile, "--public-key", publicKey, "--private-key", privateKey},
			err:          fmt.Errorf("profile test already exists, use `config set` to modify"),
			stdoutString: "Check the https://docs.pingcap.com/tidbcloud/api/v1beta#section/Authentication/API-Key-Management for more information about how to create API keys.",
		},
	}

	for _, tt := range tests {
		suite.T().Run(tt.name, func(t *testing.T) {
			err := viper.ReadInConfig()
			assert.Nil(err)

			cmd := CreateCmd(suite.h)
			suite.h.IOStreams.Out.(*bytes.Buffer).Reset()
			suite.h.IOStreams.Err.(*bytes.Buffer).Reset()
			cmd.SetArgs(tt.args)
			err = cmd.Execute()
			assert.Equal(tt.err, err)

			assert.Contains(suite.h.IOStreams.Out.(*bytes.Buffer).String(), tt.stdoutString)
			assert.Equal(tt.stderrString, suite.h.IOStreams.Err.(*bytes.Buffer).String())
		})
	}
}

func TestCreateConfigSuite(t *testing.T) {
	suite.Run(t, new(CreateConfigSuite))
}

func TestCreatePrivateKeyStdin(t *testing.T) {
	for _, tc := range []struct {
		name             string
		args             []string
		input, want, key string
	}{
		{name: "stdin", args: []string{"--profile-name", "stdin", "--public-key", "public-test", "--private-key-stdin"}, input: " private-test-secret \r\n", key: " private-test-secret "},
		{name: "legacy", args: []string{"--profile-name", "legacy", "--private-key", "legacy-test-secret"}, key: "legacy-test-secret"},
		{name: "empty profile", args: []string{"--profile-name", "", "--private-key-stdin"}, input: "private-test-secret", want: "profile-name"},
		{name: "missing profile", args: []string{"--private-key-stdin"}, input: "private-test-secret", want: "required flag"},
		{name: "conflict", args: []string{"--profile-name", "conflict", "--private-key-stdin", "--private-key", "legacy-test-secret"}, input: "private-test-secret", want: "if any flags"},
		{name: "empty", args: []string{"--profile-name", "empty", "--private-key-stdin"}, want: "empty"},
		{name: "too large", args: []string{"--profile-name", "large", "--private-key-stdin"}, input: strings.Repeat("x", (1<<20)+1), want: "1 MiB"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			viper.AddConfigPath(t.TempDir())
			viper.SetConfigType("toml")
			viper.SetConfigName(".tidbcloud-cli")
			require.NoError(t, viper.SafeWriteConfig())
			require.NoError(t, viper.ReadInConfig())
			h := &internal.Helper{IOStreams: iostream.Test()}
			cmd := CreateCmd(h)
			cmd.SilenceUsage, cmd.SilenceErrors = true, true
			cmd.SetOut(h.IOStreams.Out)
			cmd.SetErr(h.IOStreams.Err)
			input := strings.NewReader(tc.input)
			cmd.SetIn(input)
			cmd.SetArgs(tc.args)
			err := cmd.Execute()
			if tc.want != "" {
				require.ErrorContains(t, err, tc.want)
				require.NotContains(t, err.Error(), "private-test-secret")
				require.NotContains(t, err.Error(), "legacy-test-secret")
				if tc.name == "missing profile" || tc.name == "empty profile" || tc.name == "conflict" {
					require.Equal(t, len(tc.input), input.Len())
				}
			} else {
				require.NoError(t, err)
				data, err := os.ReadFile(viper.ConfigFileUsed())
				require.NoError(t, err)
				require.Contains(t, string(data), tc.key)
				require.NoError(t, viper.ReadInConfig())
				require.Equal(t, tc.key, viper.GetString(tc.name+".private-key"))
				stat, err := os.Stat(filepath.Clean(viper.ConfigFileUsed()))
				require.NoError(t, err)
				if runtime.GOOS != "windows" {
					require.Equal(t, os.FileMode(0600), stat.Mode().Perm())
				}
			}
			output := h.IOStreams.Out.(*bytes.Buffer).String() + h.IOStreams.Err.(*bytes.Buffer).String()
			require.NotContains(t, output, "private-test-secret")
			require.NotContains(t, output, "legacy-test-secret")
		})
	}
}
