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

package installer

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidbcloud/tidbcloud-cli/internal/release"
)

func testArchive(t *testing.T, names []string, link bool) []byte {
	t.Helper()
	var out bytes.Buffer
	gz := gzip.NewWriter(&out)
	tw := tar.NewWriter(gz)
	for _, name := range names {
		h := &tar.Header{Name: name, Mode: 0755, Size: int64(len("new binary")), Typeflag: tar.TypeReg}
		if link {
			h.Typeflag = tar.TypeSymlink
			h.Linkname = "/outside"
			h.Size = 0
		}
		require.NoError(t, tw.WriteHeader(h))
		if !link {
			_, err := tw.Write([]byte("new binary"))
			require.NoError(t, err)
		}
	}
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())
	return out.Bytes()
}
func TestSignedUpgrade(t *testing.T) {
	for _, name := range []string{"valid", "HTTPS mirror", "new destination", "new directory", "new destination tampered archive", "new directory bad signature", "tampered archive", "tampered manifest and checksum", "missing signature", "unknown key", "wrong size", "unsupported platform", "traversal", "symlink", "duplicate binary", "missing binary", "canceled", "invalid destination", "rename failure", "oversized manifest", "wrong signed version", "truncated archive", "inflight canceled"} {
		t.Run(name, func(t *testing.T) {
			if name == "rename failure" && ((runtime.GOOS != "linux" && runtime.GOOS != "darwin") || os.Geteuid() == 0) {
				t.Skip("requires Unix directory permissions enforced for a non-root user")
			}
			archive := testArchive(t, []string{"LICENSE", "ticloud"}, false)
			switch name {
			case "traversal":
				archive = testArchive(t, []string{"../escape", "ticloud"}, false)
			case "symlink":
				archive = testArchive(t, []string{"ticloud"}, true)
			case "duplicate binary":
				archive = testArchive(t, []string{"ticloud", "ticloud"}, false)
			case "missing binary":
				archive = testArchive(t, []string{"README"}, false)
			}
			if name == "truncated archive" {
				archive = archive[:len(archive)/2]
			}
			pub, key, err := ed25519.GenerateKey(rand.Reader)
			require.NoError(t, err)
			keys := map[string]ed25519.PublicKey{"test": pub}
			dir := t.TempDir()
			for _, target := range release.Targets {
				require.NoError(t, os.WriteFile(filepath.Join(dir, release.ArchiveName("v1.2.3", target.OS, target.Arch)), archive, 0600))
			}
			var script strings.Builder
			script.WriteString("#!/bin/sh\nversion=\"1.2.3\"\nbootstrap_checksums='\n# BEGIN BOOTSTRAP CHECKSUMS\n")
			for _, platform := range release.BootstrapTargets {
				name := release.BootstrapName("v1.2.3", platform.OS, platform.Arch)
				content := []byte("bootstrap fixture")
				require.NoError(t, os.WriteFile(filepath.Join(dir, name), content, 0600))
				fmt.Fprintf(&script, "%x  %s\n", sha256.Sum256(content), name)
			}
			script.WriteString("# END BOOTSTRAP CHECKSUMS\n'\nexit 1 # must never execute this\n")
			require.NoError(t, os.WriteFile(filepath.Join(dir, "install.sh"), []byte(script.String()), 0600))
			m, err := release.BuildManifest(dir, "v1.2.3", strings.Repeat("a", 40), "test")
			require.NoError(t, err)
			if name == "wrong signed version" {
				m.Version = "v1.2.4"
				for i := range m.Assets {
					m.Assets[i].Name = strings.ReplaceAll(m.Assets[i].Name, "1.2.3", "1.2.4")
				}
			}
			if name == "wrong size" {
				m.Assets[0].Size++
			}
			data, sig, err := release.Sign(m, key, keys)
			require.NoError(t, err)
			if name == "oversized manifest" {
				data = bytes.Repeat([]byte("x"), release.MaxManifestSize+1)
			}
			if name == "tampered archive" || name == "new destination tampered archive" {
				archive = append(archive, 'x')
			}
			if name == "new directory bad signature" {
				sig[0] ^= 0xff
			}
			if name == "tampered manifest and checksum" {
				m.Assets[0].SHA256 = strings.Repeat("0", 64)
				data, err = json.Marshal(m)
				require.NoError(t, err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			targetDir := t.TempDir()
			target := filepath.Join(targetDir, "ticloud")
			require.NoError(t, os.WriteFile(target, []byte("old binary"), 0755))
			oldFile, err := os.Open(target)
			require.NoError(t, err)
			// Capture the file ID eagerly on Windows, then release the handle
			// before installation so it cannot prevent binary replacement.
			oldInfo, err := oldFile.Stat()
			require.NoError(t, oldFile.Close())
			require.NoError(t, err)
			firstInstall := strings.HasPrefix(name, "new ")
			if firstInstall {
				require.NoError(t, os.Remove(target))
				if strings.HasPrefix(name, "new directory") {
					target = filepath.Join(targetDir, "tools", "bin", "ticloud")
				}
			}
			if name == "rename failure" {
				t.Cleanup(func() { require.NoError(t, os.Chmod(targetDir, 0700)) })
			}
			var requests []string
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
				case release.ArchiveName("v1.2.3", "linux", "amd64"):
					if name == "inflight canceled" {
						cancel()
						return
					}
					if name == "rename failure" {
						// Staging already exists; extraction can finish, but rename
						// into the now read-only parent must fail in the real OS.
						if err := os.Chmod(targetDir, 0500); err != nil {
							t.Errorf("make destination directory read-only: %v", err)
							w.WriteHeader(http.StatusInternalServerError)
							return
						}
					}
					_, _ = w.Write(archive)
				default:
					t.Errorf("unexpected request: %s", r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer server.Close()
			if name == "invalid destination" {
				require.NoError(t, os.Remove(target))
				require.NoError(t, os.Mkdir(target, 0700))
			}
			u := Installer{Client: server.Client(), BaseURL: server.URL, Keys: keys, GOOS: "linux", Arch: "amd64"}
			mirrorRequested := false
			if name == "HTTPS mirror" {
				mirror := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path != "/v1.2.3/ticloud_1.2.3_linux_amd64.tar.gz" {
						t.Errorf("metadata must use the official release origin: %s", r.URL.Path)
						w.WriteHeader(http.StatusNotFound)
						return
					}
					mirrorRequested = true
					_, _ = w.Write(archive)
				}))
				t.Cleanup(mirror.Close)
				u.ArchiveBaseURL = mirror.URL
			}
			if name == "unknown key" {
				u.Keys = nil
			}
			if name == "unsupported platform" {
				u.Arch = "386"
			}
			if name == "canceled" {
				cancel()
			}
			err = u.Install(ctx, "v1.2.3", target)
			if name == "rename failure" {
				require.NoError(t, os.Chmod(targetDir, 0700))
				var renameErr *os.LinkError
				require.ErrorAs(t, err, &renameErr, "must exercise the rename commit point")
				require.Equal(t, "rename", renameErr.Op)
				require.Equal(t, target, renameErr.New)
				require.ErrorIs(t, err, os.ErrPermission)
			}
			success := name == "valid" || name == "HTTPS mirror" || name == "new destination" || name == "new directory"
			if success {
				require.NoError(t, err)
				got, e := os.ReadFile(target)
				require.NoError(t, e)
				require.Equal(t, "new binary", string(got))
				info, e := os.Stat(target)
				require.NoError(t, e)
				if !firstInstall {
					require.False(t, os.SameFile(oldInfo, info), "successful upgrades must replace the executable atomically")
				}
			} else {
				require.Error(t, err)
				if firstInstall {
					require.NoFileExists(t, target, "failed authentication must not install a binary")
				} else if name != "invalid destination" {
					got, e := os.ReadFile(target)
					require.NoError(t, e)
					require.Equal(t, "old binary", string(got))
					info, e := os.Stat(target)
					require.NoError(t, e)
					require.True(t, os.SameFile(oldInfo, info), "the old executable must not be recreated")
					require.Equal(t, oldInfo.Mode(), info.Mode())
				}
			}
			if name == "HTTPS mirror" {
				require.True(t, mirrorRequested)
			}
			if name == "inflight canceled" {
				require.Contains(t, requests, "/v1.2.3/"+release.ArchiveName("v1.2.3", "linux", "amd64"))
			}
			for _, r := range requests {
				require.NotContains(t, r, "install.sh")
				require.NotContains(t, r, "checksums.txt")
			}
			if name == "new directory bad signature" {
				require.NoDirExists(t, filepath.Dir(target), "authenticate before creating an installation directory")
				return
			}
			files, e := os.ReadDir(filepath.Dir(target))
			require.NoError(t, e)
			if name == "rename failure" {
				// The read-only parent prevents removing the staging directory
				// itself. Its contents must be removed before TempDir cleans up.
				for _, file := range files {
					if file.Name() == "ticloud" {
						continue
					}
					require.True(t, file.IsDir())
					require.True(t, strings.HasPrefix(file.Name(), ".ticloud-upgrade-"))
					contents, e := os.ReadDir(filepath.Join(targetDir, file.Name()))
					require.NoError(t, e)
					require.Empty(t, contents, "staged archive and executable must be removed")
				}
			} else if firstInstall && !success {
				require.Empty(t, files, "failed first install must remove staging files")
			} else {
				require.Len(t, files, 1, "staging files must be removed")
			}
		})
	}
}
func TestReleaseDownloadRejectsHTTPAndDowngrade(t *testing.T) {
	received := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { received = true }))
	defer target.Close()
	source := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, http.StatusFound) }))
	defer source.Close()
	u := Installer{Client: source.Client(), BaseURL: source.URL}
	var out bytes.Buffer
	require.Error(t, u.fetch(context.Background(), "v1.2.3", release.ManifestName, release.MaxManifestSize, &out))
	require.False(t, received)
	u.BaseURL = target.URL
	require.Error(t, u.fetch(context.Background(), "v1.2.3", release.ManifestName, release.MaxManifestSize, &out))
	require.False(t, received)
}
