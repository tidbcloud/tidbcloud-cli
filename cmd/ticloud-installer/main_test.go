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

// Package release authenticates release manifests against a compiled-in trust store.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tidbcloud/tidbcloud-cli/internal/release"
)

func installerFixture(t *testing.T) (map[string]ed25519.PublicKey, []byte, []byte, []byte, ed25519.PrivateKey) {
	t.Helper()
	var archive bytes.Buffer
	gz := gzip.NewWriter(&archive)
	tw := tar.NewWriter(gz)
	binary := []byte("authenticated first installation")
	require.NoError(t, tw.WriteHeader(&tar.Header{Name: "ticloud", Typeflag: tar.TypeReg, Mode: 0755, Size: int64(len(binary))}))
	_, err := tw.Write(binary)
	require.NoError(t, err)
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())
	dir := t.TempDir()
	for _, target := range release.Targets {
		require.NoError(t, os.WriteFile(filepath.Join(dir, release.ArchiveName("v1.2.3", target.OS, target.Arch)), archive.Bytes(), 0600))
	}
	var script strings.Builder
	script.WriteString("#!/bin/sh\nversion=\"1.2.3\"\nbootstrap_checksums='\n# BEGIN BOOTSTRAP CHECKSUMS\n")
	for _, target := range release.BootstrapTargets {
		name := release.BootstrapName("v1.2.3", target.OS, target.Arch)
		content := []byte("bootstrap fixture")
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), content, 0600))
		fmt.Fprintf(&script, "%x  %s\n", sha256.Sum256(content), name)
	}
	script.WriteString("# END BOOTSTRAP CHECKSUMS\n'\n")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "install.sh"), []byte(script.String()), 0600))
	m, err := release.BuildManifest(dir, "v1.2.3", strings.Repeat("a", 40), "test")
	require.NoError(t, err)
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	keys := map[string]ed25519.PublicKey{"test": pub}
	data, sig, err := release.Sign(m, key, keys)
	require.NoError(t, err)
	return keys, data, sig, archive.Bytes(), key
}

func TestInstallerAuthenticatesFirstInstallation(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("bootstrap installation supports Linux/macOS")
	}
	for _, name := range []string{"valid", "parent pid 1", "negative parent pid", "bad signature", "tampered archive", "missing signature", "unknown key", "invalid mirror"} {
		t.Run(name, func(t *testing.T) {
			keys, data, sig, archive, _ := installerFixture(t)
			if name == "bad signature" {
				sig[0] ^= 0xff
			}
			if name == "tampered archive" {
				archive = append(archive, 'x')
			}
			home := filepath.Join(t.TempDir(), "custom home")
			t.Setenv("TICLOUD_HOME", home)
			t.Setenv("TICLOUD_MIRRORS", "")
			if name == "invalid mirror" {
				t.Setenv("TICLOUD_MIRRORS", "https://user:credential@mirror.example/path?token=secret")
			}
			requests := []string{}
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests = append(requests, r.URL.Path)
				switch filepath.Base(r.URL.Path) {
				case release.ManifestName:
					_, _ = w.Write(data)
				case release.SignatureName:
					if name == "missing signature" {
						w.WriteHeader(404)
					} else {
						_, _ = w.Write(sig)
					}
				case release.ArchiveName("v1.2.3", runtime.GOOS, runtime.GOARCH):
					_, _ = w.Write(archive)
				default:
					w.WriteHeader(404)
				}
			}))
			defer server.Close()
			if name == "unknown key" {
				keys = nil
			}
			var out bytes.Buffer
			args := []string{"--version", "v1.2.3"}
			if name == "parent pid 1" {
				args = append(args, "--parent-pid", "1")
			} else if name == "negative parent pid" {
				args = append(args, "--parent-pid", "-1")
			}
			err := run(context.Background(), args, keys, server.Client(), server.URL, &out)
			target := filepath.Join(home, "bin", "ticloud")
			if name == "valid" || name == "parent pid 1" {
				require.NoError(t, err)
				binary, e := os.ReadFile(target)
				require.NoError(t, e)
				require.Equal(t, "authenticated first installation", string(binary))
				require.Contains(t, out.String(), target)
				require.Contains(t, out.String(), "PATH")
			} else {
				require.Error(t, err)
				require.NoFileExists(t, target)
				require.Empty(t, out.String())
				require.NotContains(t, err.Error(), "credential")
				require.NotContains(t, err.Error(), "token=secret")
			}
			for _, path := range requests {
				require.NotContains(t, path, "install.sh")
				require.NotContains(t, path, "checksums.txt")
			}
		})
	}
}

// A subprocess fixture exercises real parent death without allowing the
// production command to accept network or trust overrides from the environment.
func TestInstallerProcess(t *testing.T) {
	uri := os.Getenv("INSTALLER_TEST_SERVER")
	if uri == "" {
		return
	}
	pub, err := base64.StdEncoding.DecodeString(os.Getenv("INSTALLER_TEST_PUBLIC_KEY"))
	if err != nil {
		os.Exit(2)
	}
	cert, err := base64.StdEncoding.DecodeString(os.Getenv("INSTALLER_TEST_CERT"))
	if err != nil {
		os.Exit(2)
	}
	parsed, err := x509.ParseCertificate(cert)
	if err != nil {
		os.Exit(2)
	}
	pool := x509.NewCertPool()
	pool.AddCert(parsed)
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	defer transport.CloseIdleConnections()
	if err := os.WriteFile(os.Getenv("INSTALLER_TEST_PID_FILE"), []byte(strconv.Itoa(os.Getpid())), 0600); err != nil {
		os.Exit(2)
	}
	args := os.Args
	for i, arg := range args {
		if arg == "--" {
			args = args[i+1:]
			break
		}
	}
	var out bytes.Buffer
	err = run(context.Background(), args, map[string]ed25519.PublicKey{"test": pub}, &http.Client{Transport: transport}, uri, &out)
	if err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

func TestLegacyUpgradeCancellationStopsInstaller(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("legacy installer uses /bin/sh")
	}
	keys, data, sig, archive, _ := installerFixture(t)
	started := make(chan struct{})
	canceled := make(chan struct{})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch filepath.Base(r.URL.Path) {
		case release.ManifestName:
			_, _ = w.Write(data)
		case release.SignatureName:
			_, _ = w.Write(sig)
		default:
			close(started)
			<-r.Context().Done()
			close(canceled)
			_, _ = w.Write(archive)
		}
	}))
	t.Cleanup(server.Close)
	home := t.TempDir()
	pidFile := filepath.Join(home, "installer.pid")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	quoted := "'" + strings.ReplaceAll(os.Args[0], "'", "'\"'\"'") + "'"
	// A trailing status command prevents the shell from exec-optimizing away
	// the parent that the old client's CommandContext would kill on timeout.
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", quoted+" -test.run=^TestInstallerProcess$ -- --version v1.2.3 --parent-pid $$; status=$?; exit $status")
	cmd.WaitDelay = time.Second
	cmd.Env = append(os.Environ(), "TICLOUD_HOME="+home, "TICLOUD_MIRRORS=", "INSTALLER_TEST_SERVER="+server.URL, "INSTALLER_TEST_PUBLIC_KEY="+base64.StdEncoding.EncodeToString(keys["test"]), "INSTALLER_TEST_CERT="+base64.StdEncoding.EncodeToString(server.Certificate().Raw), "INSTALLER_TEST_PID_FILE="+pidFile)
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		cancel()
		if data, err := os.ReadFile(pidFile); err == nil {
			if pid, err := strconv.Atoi(string(data)); err == nil {
				if p, err := os.FindProcess(pid); err == nil {
					_ = p.Kill()
					_ = p.Release()
				}
			}
		}
	})
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		cancel()
		_ = cmd.Wait()
		t.Fatal("installer did not start archive request: " + output.String())
	}
	cancel()
	require.Error(t, cmd.Wait())
	select {
	case <-canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("installer kept downloading after the legacy shell was killed")
	}
	require.NoFileExists(t, filepath.Join(home, "bin", "ticloud"))
}

func TestOfficialScriptWithRealInstaller(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("official shell installation supports Linux/macOS")
	}
	source, err := os.ReadFile(filepath.Join("..", "..", "install.sh"))
	require.NoError(t, err)
	for _, name := range []string{"first install", "legacy upgrade", "tampered bootstrap", "tampered signature"} {
		t.Run(name, func(t *testing.T) {
			keys, data, sig, archive, key := installerFixture(t)
			dir := t.TempDir()
			home := filepath.Join(dir, "installation")
			target := filepath.Join(home, "bin", "ticloud")
			if name != "first install" {
				require.NoError(t, os.MkdirAll(filepath.Dir(target), 0700))
				require.NoError(t, os.WriteFile(target, []byte("old binary"), 0755))
			}
			// The downloaded fixture delegates to the actual Go install implementation
			// with synthetic TLS/key inputs confined to the test subprocess.
			quoted := "'" + strings.ReplaceAll(os.Args[0], "'", "'\"'\"'") + "'"
			wrapper := []byte("#!/bin/sh\nexec " + quoted + " -test.run=^TestInstallerProcess$ -- \"$@\"\n")
			var manifest release.Manifest
			require.NoError(t, json.Unmarshal(data, &manifest))
			for i := range manifest.Assets {
				if strings.HasPrefix(manifest.Assets[i].Name, "ticloud-installer_") {
					manifest.Assets[i].SHA256 = fmt.Sprintf("%x", sha256.Sum256(wrapper))
					manifest.Assets[i].Size = int64(len(wrapper))
				}
			}
			script, err := release.UpdateInstallerScript(source, manifest)
			require.NoError(t, err)
			for i := range manifest.Assets {
				if manifest.Assets[i].Name == "install.sh" {
					manifest.Assets[i].SHA256 = fmt.Sprintf("%x", sha256.Sum256(script))
					manifest.Assets[i].Size = int64(len(script))
				}
			}
			data, sig, err = release.Sign(manifest, key, keys)
			require.NoError(t, err)
			if name == "tampered signature" {
				sig[0] ^= 0xff
			}
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch filepath.Base(r.URL.Path) {
				case release.ManifestName:
					_, _ = w.Write(data)
				case release.SignatureName:
					_, _ = w.Write(sig)
				case release.ArchiveName("v1.2.3", runtime.GOOS, runtime.GOARCH):
					_, _ = w.Write(archive)
				default:
					t.Errorf("unexpected install request: %s", r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer server.Close()
			if name == "tampered bootstrap" {
				wrapper = append(wrapper, []byte("# modified after trusted hash was pinned\n")...)
			}
			wrapperPath := filepath.Join(dir, "downloaded-helper")
			require.NoError(t, os.WriteFile(wrapperPath, wrapper, 0700))
			commands := filepath.Join(dir, "commands")
			require.NoError(t, os.Mkdir(commands, 0700))
			curl := `#!/bin/sh
while [ "$#" -gt 0 ]; do
 case "$1" in
  https://*) url=$1 ;;
  -o) shift; destination=$1 ;;
 esac
 shift
done
case "$url" in
 https://github.com/tidbcloud/tidbcloud-cli/releases/download/v1.2.3/ticloud-installer_*) /bin/cp "$INSTALLER_TEST_WRAPPER" "$destination" ;;
 *) exit 22 ;;
esac
`
			require.NoError(t, os.WriteFile(filepath.Join(commands, "curl"), []byte(curl), 0700))
			scriptPath := filepath.Join(dir, "install.sh")
			require.NoError(t, os.WriteFile(scriptPath, script, 0700))
			var command *exec.Cmd
			if name == "legacy upgrade" {
				command = exec.Command("/bin/sh", "-c", string(script))
			} else {
				command = exec.Command("/bin/sh", scriptPath)
			}
			pidFile := filepath.Join(dir, "installer.pid")
			command.Env = append(os.Environ(), "HOME="+dir, "SHELL=/bin/sh", "PATH="+commands+string(os.PathListSeparator)+filepath.Dir(target)+string(os.PathListSeparator)+os.Getenv("PATH"), "TICLOUD_HOME="+home, "TICLOUD_VERSION=1.2.3", "TICLOUD_MIRRORS=", "INSTALLER_TEST_SERVER="+server.URL, "INSTALLER_TEST_PUBLIC_KEY="+base64.StdEncoding.EncodeToString(keys["test"]), "INSTALLER_TEST_CERT="+base64.StdEncoding.EncodeToString(server.Certificate().Raw), "INSTALLER_TEST_PID_FILE="+pidFile, "INSTALLER_TEST_WRAPPER="+wrapperPath)
			output, err := command.CombinedOutput()
			binary, readErr := os.ReadFile(target)
			if strings.HasPrefix(name, "tampered") {
				require.Error(t, err, string(output))
				require.NoError(t, readErr)
				require.Equal(t, "old binary", string(binary))
				if name == "tampered bootstrap" {
					require.NoFileExists(t, pidFile, "untrusted bootstrap must not execute")
				}
			} else {
				require.NoError(t, err, string(output))
				require.NoError(t, readErr)
				require.Equal(t, "authenticated first installation", string(binary))
				require.Contains(t, string(output), target)
			}
		})
	}
}
