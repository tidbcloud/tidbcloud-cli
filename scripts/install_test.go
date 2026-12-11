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
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const checksumStart = "# BEGIN BOOTSTRAP CHECKSUMS"
const checksumEnd = "# END BOOTSTRAP CHECKSUMS"

func bootstrapTable(source, entries string) string {
	block := "bootstrap_checksums='\n" + checksumStart + "\n" + entries + checksumEnd + "\n'\n"
	pattern := regexp.MustCompile(`(?ms)^bootstrap_checksums='\n.*?^'\n`)
	if pattern.MatchString(source) {
		return pattern.ReplaceAllLiteralString(source, block)
	}
	return block + source
}

// This fixture deliberately has observable execution and installation effects:
// changing the downloaded bytes must prevent both effects before it is run.
const fixtureInstaller = `#!/bin/sh
printf '%s\n' "$@" > "$INSTALL_TEST_ARGUMENTS"
printf '%s\n' "$TICLOUD_MIRRORS" >> "$INSTALL_TEST_ARGUMENTS"
ulimit -f > "$INSTALL_TEST_FILE_LIMIT"
printf 'executed\n' > "$INSTALL_TEST_EXECUTED"
[ "$INSTALL_TEST_HELPER_FAIL" != true ] || exit 7
mkdir -p "$TICLOUD_HOME/bin" || exit 1
printf 'new binary\n' > "$TICLOUD_HOME/bin/ticloud"
`

func TestInstallAuthenticatesBootstrapBeforeExecution(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install.sh supports macOS and Linux")
	}
	source, err := os.ReadFile("../install.sh")
	require.NoError(t, err)
	match := regexp.MustCompile(`(?m)^version="([^"]+)"$`).FindSubmatch(source)
	require.Len(t, match, 2)
	defaultVersion := string(match[1])
	limit, err := exec.Command("/bin/sh", "-c", "ulimit -f").Output()
	require.NoError(t, err)
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(fixtureInstaller)))
	tests := []struct {
		name, mirror, version, checksum, wantError string
		defaultHome, firstInstall, legacy          bool
		failFetch, tamper, failHelper, noHashTool  bool
	}{
		{name: "matching trusted hash"},
		{name: "sha256 binary marker", checksum: "binary"},
		{name: "default user home", defaultHome: true},
		{name: "first installation creates directories", firstInstall: true},
		{name: "selected version", version: "v1.2.3"},
		{name: "legacy shell command", version: "v2.3.4-beta.1", legacy: true},
		{name: "HTTPS mirror preserved", mirror: "https://mirror.example.com/ticloud/"},
		{name: "wrong trusted hash", checksum: "mismatch", wantError: "Bootstrap checksum verification failed"},
		{name: "tampered helper", tamper: true, wantError: "Bootstrap checksum verification failed"},
		{name: "missing trusted hash", checksum: "missing", wantError: "Expected exactly one trusted bootstrap checksum"},
		{name: "duplicate trusted hash", checksum: "duplicate", wantError: "Expected exactly one trusted bootstrap checksum"},
		{name: "malformed trusted hash", checksum: "malformed", wantError: "Invalid trusted bootstrap checksum"},
		{name: "failed download", failFetch: true, wantError: "Failed to install signed ticloud release"},
		{name: "helper fails", failHelper: true, wantError: "Failed to install signed ticloud release"},
		{name: "no hash dependency", noHashTool: true, wantError: "Dependency check failed"},
		{name: "unsafe version", version: "v1.2.3;id", wantError: "Invalid release version"},
		{name: "HTTP mirror", mirror: "http://mirror.example.com", wantError: "must use HTTPS"},
		{name: "empty mirror host", mirror: "https:///ticloud", wantError: "must have a host"},
		{name: "mirror credentials", mirror: "https://user@mirror.example.com", wantError: "without credentials"},
		{name: "mirror query", mirror: "https://mirror.example.com?file=", wantError: "must not contain"},
		{name: "mirror fragment", mirror: "https://mirror.example.com#file", wantError: "must not contain"},
		{name: "mirror whitespace", mirror: "https://mirror.example.com/a b", wantError: "must not contain"},
		{name: "mirror backslash", mirror: `https://mirror.example.com\path`, wantError: "must not contain"},
	}
	for _, tool := range []string{"sha256sum", "shasum"} {
		t.Run(tool, func(t *testing.T) {
			toolPath, err := exec.LookPath(tool)
			if err != nil {
				t.Skipf("%s is unavailable", tool)
			}
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					dir := t.TempDir()
					commands := filepath.Join(dir, "commands")
					userHome := filepath.Join(dir, "user")
					installHome := filepath.Join(dir, "installation tools")
					if tt.defaultHome {
						installHome = filepath.Join(userHome, ".ticloud")
					}
					binDir := filepath.Join(installHome, "bin")
					require.NoError(t, os.MkdirAll(commands, 0700))
					require.NoError(t, os.MkdirAll(userHome, 0700))
					installed := filepath.Join(binDir, "ticloud")
					if !tt.firstInstall {
						require.NoError(t, os.MkdirAll(binDir, 0700))
						require.NoError(t, os.WriteFile(installed, []byte("old binary\n"), 0700))
					}
					for _, name := range []string{"tar", "gzip", "awk", "mktemp", "cp", "rm", "mkdir", "chmod"} {
						path, err := exec.LookPath(name)
						require.NoError(t, err)
						require.NoError(t, os.Symlink(path, filepath.Join(commands, name)))
					}
					if !tt.noHashTool {
						require.NoError(t, os.Symlink(toolPath, filepath.Join(commands, tool)))
					}
					require.NoError(t, os.WriteFile(filepath.Join(commands, "uname"), []byte("#!/bin/sh\ncase \"$1\" in -s) echo Linux ;; -m) echo x86_64 ;; esac\n"), 0700))
					curl := `#!/bin/sh
while [ "$#" -gt 0 ]; do
    case "$1" in
        https://*) url=$1 ;;
        -o) shift; destination=$1 ;;
    esac
    shift
done
printf '%s\n' "$url" >> "$INSTALL_TEST_REQUESTS"
[ "$INSTALL_TEST_FAIL_FETCH" != true ] || exit 22
case "$url" in
    */ticloud-installer_*) cp "$INSTALL_TEST_DIR/helper" "$destination" ;;
    *) exit 22 ;;
esac
`
					require.NoError(t, os.WriteFile(filepath.Join(commands, "curl"), []byte(curl), 0700))
					helper := fixtureInstaller
					if tt.tamper {
						helper += "# malicious replacement\n"
					}
					require.NoError(t, os.WriteFile(filepath.Join(dir, "helper"), []byte(helper), 0600))
					version := defaultVersion
					if tt.version != "" && tt.name != "unsafe version" {
						version = strings.TrimPrefix(tt.version, "v")
					}
					filename := "ticloud-installer_" + version + "_linux_amd64"
					entry := digest + "  " + filename + "\n"
					switch tt.checksum {
					case "binary":
						entry = digest + " *" + filename + "\n"
					case "mismatch":
						entry = strings.Repeat("0", 64) + "  " + filename + "\n"
					case "missing":
						entry = digest + "  other-helper\n"
					case "duplicate":
						entry += entry
					case "malformed":
						entry = "not-a-sha256  " + filename + "\n"
					}
					prepared := bootstrapTable(string(source), entry)
					script := filepath.Join(dir, "install.sh")
					require.NoError(t, os.WriteFile(script, []byte(prepared), 0600))
					requests := filepath.Join(dir, "requests")
					executed := filepath.Join(dir, "executed")
					arguments := filepath.Join(dir, "arguments")
					fileLimit := filepath.Join(dir, "file-limit")
					cmd := exec.Command("/bin/sh", script)
					if tt.legacy {
						cmd = exec.Command("/bin/sh", "-c", prepared)
					}
					customHome := installHome
					if tt.defaultHome {
						customHome = ""
					}
					cmd.Env = append(os.Environ(),
						"PATH="+binDir+string(os.PathListSeparator)+commands,
						"HOME="+userHome, "SHELL=/bin/sh",
						"TICLOUD_HOME="+customHome, "TICLOUD_MIRRORS="+tt.mirror, "TICLOUD_VERSION="+tt.version,
						"INSTALL_TEST_DIR="+dir, "INSTALL_TEST_REQUESTS="+requests,
						"INSTALL_TEST_EXECUTED="+executed, "INSTALL_TEST_ARGUMENTS="+arguments,
						"INSTALL_TEST_FILE_LIMIT="+fileLimit,
						fmt.Sprintf("INSTALL_TEST_FAIL_FETCH=%t", tt.failFetch),
						fmt.Sprintf("INSTALL_TEST_HELPER_FAIL=%t", tt.failHelper),
					)
					output, err := cmd.CombinedOutput()
					if tt.wantError != "" {
						require.Error(t, err, string(output))
						require.Contains(t, string(output), tt.wantError)
						got, readErr := os.ReadFile(installed)
						require.NoError(t, readErr)
						require.Equal(t, "old binary\n", string(got))
						if !tt.failHelper {
							require.NoFileExists(t, executed, "untrusted or unavailable helpers must never execute")
						}
						return
					}
					require.NoError(t, err, string(output))
					got, readErr := os.ReadFile(installed)
					require.NoError(t, readErr)
					require.Equal(t, "new binary\n", string(got))
					require.FileExists(t, executed)
					gotArgs, readErr := os.ReadFile(arguments)
					require.NoError(t, readErr)
					require.Equal(t, "--version\n"+version+"\n--parent-pid\n"+strconv.Itoa(cmd.Process.Pid)+"\n"+tt.mirror+"\n", string(gotArgs))
					gotLimit, readErr := os.ReadFile(fileLimit)
					require.NoError(t, readErr)
					require.Equal(t, string(limit), string(gotLimit), "bootstrap download limits must not restrict signed archive installation")
					gotRequests, readErr := os.ReadFile(requests)
					require.NoError(t, readErr)
					require.Equal(t, "https://github.com/tidbcloud/tidbcloud-cli/releases/download/v"+version+"/"+filename+"\n", string(gotRequests))
				})
			}
		})
	}
}

func TestPrepareInstaller(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the release installer is prepared with /bin/sh")
	}
	repo, err := filepath.Abs("..")
	require.NoError(t, err)
	sourcePath := filepath.Join(repo, "install.sh")
	source, err := os.ReadFile(sourcePath)
	require.NoError(t, err)
	for _, version := range []string{"1.2.3", "v2.3.4-beta.1"} {
		t.Run(version, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "release", "install.sh")
			cmd := exec.Command("/bin/sh", "scripts/prepare-installer.sh", version, output)
			cmd.Dir = repo
			log, err := cmd.CombinedOutput()
			require.NoError(t, err, string(log))
			installer, err := os.ReadFile(output)
			require.NoError(t, err)
			require.Contains(t, string(installer), "\nversion=\""+strings.TrimPrefix(version, "v")+"\"\n")
			currentSource, err := os.ReadFile(sourcePath)
			require.NoError(t, err)
			require.Equal(t, source, currentSource)
		})
	}
	for _, version := range []string{"", "latest", "1.2.3/other", "1.2.3\nother"} {
		t.Run("invalid "+version, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "install.sh")
			cmd := exec.Command("/bin/sh", "scripts/prepare-installer.sh", version, output)
			cmd.Dir = repo
			log, err := cmd.CombinedOutput()
			require.Error(t, err)
			require.Contains(t, string(log), "Invalid release version")
			require.NoFileExists(t, output)
		})
	}
}

func TestPrepareInstallerPinsBootstrapArtifacts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the release installer is prepared with /bin/sh")
	}
	repo, err := filepath.Abs("..")
	require.NoError(t, err)
	original, err := os.ReadFile(filepath.Join(repo, "install.sh"))
	require.NoError(t, err)
	for _, failure := range []string{"", "missing", "symlink", "empty", "missing markers", "duplicate markers"} {
		t.Run(failure, func(t *testing.T) {
			dir := t.TempDir()
			artifacts := filepath.Join(dir, "artifacts")
			require.NoError(t, os.Mkdir(artifacts, 0700))
			prior := strings.Repeat("a", 64) + "  ticloud-installer_0.9.0_linux_amd64\n"
			source := bootstrapTable(string(original), prior)
			if failure == "missing markers" {
				source = strings.Replace(source, checksumStart, "# not a marker", 1)
			}
			if failure == "duplicate markers" {
				source = strings.Replace(source, checksumStart, checksumStart+"\n"+checksumStart, 1)
			}
			require.NoError(t, os.WriteFile(filepath.Join(dir, "install.sh"), []byte(source), 0600))
			expected := make([]string, 0, 4)
			for _, platform := range []string{"linux_amd64", "linux_arm64", "darwin_amd64", "darwin_arm64"} {
				filename := "ticloud-installer_1.2.3_" + platform
				data := []byte("helper for " + platform)
				file := filepath.Join(artifacts, filename)
				require.NoError(t, os.WriteFile(file, data, 0600))
				expected = append(expected, fmt.Sprintf("%x  %s", sha256.Sum256(data), filename))
			}
			file := filepath.Join(artifacts, "ticloud-installer_1.2.3_linux_amd64")
			switch failure {
			case "missing":
				require.NoError(t, os.Remove(file))
			case "symlink":
				require.NoError(t, os.Remove(file))
				require.NoError(t, os.Symlink(filepath.Join(artifacts, "ticloud-installer_1.2.3_linux_arm64"), file))
			case "empty":
				require.NoError(t, os.WriteFile(file, nil, 0600))
			}
			output := filepath.Join(dir, "output", "install.sh")
			require.NoError(t, os.Mkdir(filepath.Dir(output), 0700))
			require.NoError(t, os.WriteFile(output, []byte("existing output\n"), 0600))
			command := exec.Command("/bin/sh", filepath.Join(repo, "scripts/prepare-installer.sh"), "v1.2.3", output, artifacts)
			command.Dir = dir
			log, err := command.CombinedOutput()
			got, readErr := os.ReadFile(output)
			require.NoError(t, readErr)
			if failure != "" {
				require.Error(t, err, string(log))
				require.Equal(t, "existing output\n", string(got))
			} else {
				require.NoError(t, err, string(log))
				require.Contains(t, string(got), "\nversion=\"1.2.3\"\n")
				require.Contains(t, string(got), prior)
				for _, entry := range expected {
					require.Contains(t, string(got), entry)
				}
				syntax := exec.Command("/bin/sh", "-n", output)
				syntaxOutput, syntaxErr := syntax.CombinedOutput()
				require.NoError(t, syntaxErr, string(syntaxOutput))
			}
			unchanged, readErr := os.ReadFile(filepath.Join(dir, "install.sh"))
			require.NoError(t, readErr)
			require.Equal(t, source, string(unchanged))
		})
	}
}
