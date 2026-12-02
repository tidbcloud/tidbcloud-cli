// Copyright 2026 PingCAP, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package scripts_test

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuildBootstrapRejectsUnsafeVersion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("release build script runs on Unix")
	}
	script, err := filepath.Abs("build-bootstrap-installers.sh")
	require.NoError(t, err)
	for _, version := range []string{"", "latest", "1.2.3/other", "1.2.3;touch injected", "1.2.3$(touch injected)", "1.2.3\nother"} {
		t.Run(version, func(t *testing.T) {
			dir := t.TempDir()
			cmd := exec.Command("/bin/sh", script, version)
			cmd.Dir = dir
			output, err := cmd.CombinedOutput()
			require.Error(t, err)
			require.Contains(t, string(output), "Invalid release version")
			require.NoDirExists(t, filepath.Join(dir, ".make"))
			require.NoFileExists(t, filepath.Join(dir, "injected"))
		})
	}
}

func TestLegacyChecksumValidation(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("release workflow runs on Linux")
	}
	command := exec.Command("python3", "-B", "test_validate_legacy_checksums.py")
	output, err := command.CombinedOutput()
	require.NoError(t, err, string(output))
}
