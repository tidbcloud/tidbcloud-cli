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

package release

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const installerTemplate = "#!/bin/sh\nversion=\"0.1.0\"\nbootstrap_checksums='\n# BEGIN BOOTSTRAP CHECKSUMS\n# END BOOTSTRAP CHECKSUMS\n'\necho \"$version\"\n"

func installerManifest() Manifest {
	m := Manifest{Schema: 1, Version: "v1.2.3", Commit: strings.Repeat("a", 40), KeyID: "test"}
	for _, target := range Targets {
		m.Assets = append(m.Assets, Asset{Name: ArchiveName(m.Version, target.OS, target.Arch), OS: target.OS, Arch: target.Arch, Size: 1, SHA256: strings.Repeat("a", 64)})
	}
	for i, target := range BootstrapTargets {
		m.Assets = append(m.Assets, Asset{Name: BootstrapName(m.Version, target.OS, target.Arch), Size: 1, SHA256: fmt.Sprintf("%064x", i+1)})
	}
	m.Assets = append(m.Assets, Asset{Name: "install.sh", Size: 1, SHA256: strings.Repeat("b", 64)})
	return m
}

func TestUpdateInstallerScriptPinsAuthenticatedHelpers(t *testing.T) {
	m := installerManifest()
	historic := strings.Repeat("f", 64) + "  ticloud-installer_0.1.0_linux_amd64\n"
	replaced := strings.Repeat("f", 64) + "  ticloud-installer_1.2.3_linux_amd64\n"
	source := strings.Replace(installerTemplate, "# END BOOTSTRAP CHECKSUMS", historic+replaced+"# END BOOTSTRAP CHECKSUMS", 1)
	input := []byte(source)
	before := append([]byte(nil), input...)
	updated, err := UpdateInstallerScript(input, m)
	require.NoError(t, err)
	require.Contains(t, string(updated), "version=\"1.2.3\"")
	require.Contains(t, string(updated), historic)
	require.NotContains(t, string(updated), replaced)
	for i, target := range BootstrapTargets {
		name := BootstrapName(m.Version, target.OS, target.Arch)
		require.Contains(t, string(updated), fmt.Sprintf("%064x  %s\n", i+1, name))
		require.Equal(t, 1, strings.Count(string(updated), "  "+name+"\n"))
	}
	require.NoError(t, ValidateInstallerScript(updated, m))
	again, err := UpdateInstallerScript(updated, m)
	require.NoError(t, err)
	require.Equal(t, updated, again)
	require.Equal(t, before, input, "input must remain untouched")
}

func TestInstallerScriptRejectsInvalidBootstrapMetadata(t *testing.T) {
	m := installerManifest()
	valid, err := UpdateInstallerScript([]byte(installerTemplate), m)
	require.NoError(t, err)
	for _, tt := range []struct{ name, source string }{
		{"missing version", strings.Replace(installerTemplate, "version=\"0.1.0\"\n", "", 1)},
		{"duplicate version", installerTemplate + "version=\"1.0.0\"\n"},
		{"unexpected version override", installerTemplate + "version=\"invalid\"\n"},
		{"missing hash block", strings.Replace(installerTemplate, "# BEGIN BOOTSTRAP CHECKSUMS", "# missing", 1)},
		{"duplicate hash block", installerTemplate + "bootstrap_checksums='\n# BEGIN BOOTSTRAP CHECKSUMS\n# END BOOTSTRAP CHECKSUMS\n'\n"},
		{"invalid old hash", strings.Replace(installerTemplate, "# END BOOTSTRAP CHECKSUMS", "bad  ticloud-installer_0.1.0_linux_amd64\n# END BOOTSTRAP CHECKSUMS", 1)},
		{"unsafe old filename", strings.Replace(installerTemplate, "# END BOOTSTRAP CHECKSUMS", strings.Repeat("f", 64)+"  ../installer\n# END BOOTSTRAP CHECKSUMS", 1)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := UpdateInstallerScript([]byte(tt.source), m)
			require.Error(t, err)
		})
	}
	for _, changed := range []string{
		strings.Replace(string(valid), "version=\"1.2.3\"", "version=\"9.9.9\"", 1),
		strings.Replace(string(valid), fmt.Sprintf("%064x", 1), strings.Repeat("f", 64), 1),
		strings.Replace(string(valid), fmt.Sprintf("%064x  ticloud-installer_1.2.3_linux_amd64\n", 1), "", 1),
		strings.Replace(string(valid), "# END BOOTSTRAP CHECKSUMS", fmt.Sprintf("%064x  ticloud-installer_1.2.3_linux_amd64\n# END BOOTSTRAP CHECKSUMS", 1), 1),
	} {
		require.Error(t, ValidateInstallerScript([]byte(changed), m))
	}
}

func TestPinInstallerHashesPreservesDefaultVersion(t *testing.T) {
	m := installerManifest()
	pinned, err := PinInstallerHashes([]byte(installerTemplate), m)
	require.NoError(t, err)
	version, err := InstallerVersion(pinned)
	require.NoError(t, err)
	require.Equal(t, "v0.1.0", version)
	for i, target := range BootstrapTargets {
		require.Contains(t, string(pinned), fmt.Sprintf("%064x  %s\n", i+1, BootstrapName(m.Version, target.OS, target.Arch)))
	}
	for _, source := range []string{
		strings.Replace(installerTemplate, "0.1.0", "1..2", 1),
		installerTemplate + "version=\"1.0.0\"\n",
		strings.Replace(installerTemplate, "# BEGIN BOOTSTRAP CHECKSUMS", "# missing", 1),
	} {
		_, err := InstallerVersion([]byte(source))
		require.Error(t, err)
	}
}
