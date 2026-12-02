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

package upgrade

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidbcloud/tidbcloud-cli/internal/installer"
)

func TestInstallationPathPreservesLegacyDestination(t *testing.T) {
	home := t.TempDir()
	workingDir, err := os.Getwd()
	require.NoError(t, err)
	homeEnv := "HOME"
	if runtime.GOOS == "windows" {
		homeEnv = "USERPROFILE"
	}
	for _, tt := range []struct {
		name       string
		customHome string
		unset      bool
		noHome     bool
		want       string
	}{
		{name: "unset uses user home", unset: true, want: filepath.Join(home, ".ticloud", "bin", "ticloud")},
		{name: "empty uses user home", want: filepath.Join(home, ".ticloud", "bin", "ticloud")},
		{name: "custom path with spaces", customHome: filepath.Join(home, "custom tools"), want: filepath.Join(home, "custom tools", "bin", "ticloud")},
		{name: "relative custom path", customHome: "local tools", want: filepath.Join(workingDir, "local tools", "bin", "ticloud")},
		{name: "custom path does not require user home", customHome: filepath.Join(home, "standalone"), noHome: true, want: filepath.Join(home, "standalone", "bin", "ticloud")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(homeEnv, home)
			if tt.noHome {
				t.Setenv(homeEnv, "")
			}
			t.Setenv("TICLOUD_HOME", tt.customHome)
			if tt.unset {
				require.NoError(t, os.Unsetenv("TICLOUD_HOME"))
			}
			got, err := installer.InstallationPath()
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestUpgradeSuccessMessageReportsSafeInstallationPath(t *testing.T) {
	for _, tt := range []struct {
		name   string
		target string
		want   string
	}{
		{name: "ordinary path", target: "/tmp/工具 home/bin/ticloud", want: "/tmp/工具 home/bin/ticloud"},
		{name: "terminal controls", target: "/tmp/cli\x1b]52;c;clipboard-secret\a\x1b[31m home\x1b[0m/bin/\nticloud", want: "/tmp/cli home/bin/ticloud"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			message := upgradeSuccessMessage(tt.target)
			require.Contains(t, message, tt.want)
			require.Contains(t, message, "PATH")
			require.NotContains(t, message, "\x1b")
			require.NotContains(t, message, "clipboard-secret")
		})
	}
}
