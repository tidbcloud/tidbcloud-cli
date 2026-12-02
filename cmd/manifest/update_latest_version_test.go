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

package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidbcloud/tidbcloud-cli/internal/release"
)

const testInstaller = "#!/bin/sh\nversion=\"0.1.0\"\nbootstrap_checksums='\n# BEGIN BOOTSTRAP CHECKSUMS\n# END BOOTSTRAP CHECKSUMS\n'\necho \"$version\"\n"

func publishedManifest(tag string) release.Manifest {
	m := release.Manifest{Schema: 1, Version: tag, Commit: strings.Repeat("a", 40), KeyID: "test"}
	for _, target := range release.Targets {
		m.Assets = append(m.Assets, release.Asset{Name: release.ArchiveName(tag, target.OS, target.Arch), OS: target.OS, Arch: target.Arch, Size: 1, SHA256: strings.Repeat("a", 64)})
	}
	for i, target := range release.BootstrapTargets {
		m.Assets = append(m.Assets, release.Asset{Name: release.BootstrapName(tag, target.OS, target.Arch), Size: 1, SHA256: fmt.Sprintf("%064x", i+1)})
	}
	m.Assets = append(m.Assets, release.Asset{Name: "install.sh", Size: 1, SHA256: strings.Repeat("b", 64)})
	return m
}

func TestUpdateManifest(t *testing.T) {
	for _, tag := range []string{"v1", "v1.2.3", "v2.3.4-rc.1+dev", "v1.0.0-nightly-20261123", "", "v", "1.2.3", "latest", "vfoo", "v-1.2.3", "v1.2.3/other", "v1.2.3;id", "v1.2.3\"", "v1.2.3$(id)", "v1.2.3`id`", "v1.2.3\nother", "v1.2.3 other"} {
		t.Run(tag, func(t *testing.T) {
			t.Chdir(t.TempDir())
			require.NoError(t, os.WriteFile("install.sh", []byte(testInstaller), 0600))
			require.NoError(t, os.WriteFile("latest-version", []byte("v0.1.0"), 0600))
			valid := tag == "v1" || tag == "v1.2.3" || tag == "v2.3.4-rc.1+dev" || tag == "v1.0.0-nightly-20261123"
			m := publishedManifest(tag)
			err := updateManifest(tag, m)
			source, readErr := os.ReadFile("install.sh")
			require.NoError(t, readErr)
			latest, readErr := os.ReadFile("latest-version")
			require.NoError(t, readErr)
			if valid {
				require.NoError(t, err)
				require.Equal(t, tag, string(latest))
				require.NoError(t, release.ValidateInstallerScript(source, m))
				require.Contains(t, string(source), "version=\""+strings.TrimPrefix(tag, "v")+"\"")
			} else {
				require.Error(t, err)
				require.Equal(t, testInstaller, string(source))
				require.Equal(t, "v0.1.0", string(latest))
			}
		})
	}
}

func TestUpdateManifestRejectsUnexpectedInstaller(t *testing.T) {
	for _, source := range []string{"#!/bin/sh\necho missing\n", "version=\"1\"\nversion=\"2\"\n", "version=\"1\"\n"} {
		t.Run(source, func(t *testing.T) {
			t.Chdir(t.TempDir())
			require.NoError(t, os.WriteFile("install.sh", []byte(source), 0600))
			require.NoError(t, os.WriteFile("latest-version", []byte("v0.1.0"), 0600))
			require.Error(t, updateManifest("v1.2.3", publishedManifest("v1.2.3")))
			current, err := os.ReadFile("install.sh")
			require.NoError(t, err)
			require.Equal(t, source, string(current))
			latest, err := os.ReadFile("latest-version")
			require.NoError(t, err)
			require.Equal(t, "v0.1.0", string(latest))
		})
	}
}

func TestUpdateManifestPreservesFilesOnLatestWriteFailure(t *testing.T) {
	t.Chdir(t.TempDir())
	require.NoError(t, os.WriteFile("install.sh", []byte(testInstaller), 0600))
	require.NoError(t, os.WriteFile("latest-version", []byte("v0.1.0"), 0600))
	failure := errors.New("latest-version write failed")
	err := updateManifestFiles("v1.2.3", publishedManifest("v1.2.3"), func(name string, data []byte) error {
		if name == "latest-version" {
			staged, readErr := os.ReadFile("install.sh")
			require.NoError(t, readErr)
			stagedVersion, readErr := release.InstallerVersion(staged)
			require.NoError(t, readErr)
			require.Equal(t, "v1.2.3", stagedVersion, "must exercise rollback after installer replacement")
			return failure
		}
		return writeUpdateFile(name, data)
	})
	require.ErrorIs(t, err, failure)
	source, err := os.ReadFile("install.sh")
	require.NoError(t, err)
	require.Equal(t, testInstaller, string(source))
	latest, err := os.ReadFile("latest-version")
	require.NoError(t, err)
	require.Equal(t, "v0.1.0", string(latest))
	entries, err := os.ReadDir(".")
	require.NoError(t, err)
	require.Len(t, entries, 2, "staged metadata must be removed")
}

func TestFetchSignedManifest(t *testing.T) {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	keys := map[string]ed25519.PublicKey{"test": pub}
	for _, name := range []string{"valid", "tampered manifest", "missing signature", "unknown key", "wrong version", "oversized manifest"} {
		t.Run(name, func(t *testing.T) {
			m := publishedManifest("v1.2.3")
			if name == "wrong version" {
				m = publishedManifest("v1.2.4")
			}
			data, sig, err := release.Sign(m, key, keys)
			require.NoError(t, err)
			if name == "tampered manifest" {
				data = append(data, ' ')
			}
			if name == "oversized manifest" {
				data = []byte(strings.Repeat("x", release.MaxManifestSize+1))
			}
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/v1.2.3/" + release.ManifestName:
					_, _ = w.Write(data)
				case "/v1.2.3/" + release.SignatureName:
					if name == "missing signature" {
						w.WriteHeader(http.StatusNotFound)
					} else {
						_, _ = w.Write(sig)
					}
				default:
					t.Errorf("unexpected request %s", r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()
			trusted := keys
			if name == "unknown key" {
				trusted = nil
			}
			got, err := fetchSignedManifest(context.Background(), server.Client(), server.URL, "v1.2.3", trusted)
			if name == "valid" {
				require.NoError(t, err)
				require.Equal(t, m, got)
			} else {
				require.Error(t, err)
			}
		})
	}
}

func TestFetchManifestRejectsHTTPAndDowngrade(t *testing.T) {
	received := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { received = true }))
	defer target.Close()
	keys := map[string]ed25519.PublicKey{"test": make([]byte, 32)}
	_, err := fetchSignedManifest(context.Background(), target.Client(), target.URL, "v1.2.3", keys)
	require.Error(t, err)
	require.False(t, received)
	source := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, http.StatusFound) }))
	defer source.Close()
	_, err = fetchSignedManifest(context.Background(), source.Client(), source.URL, "v1.2.3", keys)
	require.Error(t, err)
	require.False(t, received)
}

func TestUpdateManifestBackfillsHashesWithoutDowngradingDefaults(t *testing.T) {
	for _, tt := range []struct{ current, backfill, next string }{
		{"v2.0.0", "v1.9.9", "v10.0.0"},
		{"v2.0.0", "v2.0.0-rc.1", "v2.0.1"},
	} {
		t.Run(tt.backfill, func(t *testing.T) {
			t.Chdir(t.TempDir())
			current := publishedManifest(tt.current)
			source, err := release.UpdateInstallerScript([]byte(testInstaller), current)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile("install.sh", source, 0600))
			require.NoError(t, os.WriteFile("latest-version", []byte(tt.current), 0600))
			require.NoError(t, updateManifest(tt.backfill, publishedManifest(tt.backfill)))
			updated, err := os.ReadFile("install.sh")
			require.NoError(t, err)
			latest, err := os.ReadFile("latest-version")
			require.NoError(t, err)
			require.Equal(t, tt.current, string(latest))
			require.NoError(t, release.ValidateInstallerScript(updated, current), "default installer must remain on the active release")
			for _, target := range release.BootstrapTargets {
				require.Contains(t, string(updated), release.BootstrapName(tt.backfill, target.OS, target.Arch))
			}
			next := publishedManifest(tt.next)
			require.NoError(t, updateManifest(tt.next, next))
			updated, err = os.ReadFile("install.sh")
			require.NoError(t, err)
			latest, err = os.ReadFile("latest-version")
			require.NoError(t, err)
			require.Equal(t, tt.next, string(latest))
			require.NoError(t, release.ValidateInstallerScript(updated, next))
			for _, target := range release.BootstrapTargets {
				require.Contains(t, string(updated), release.BootstrapName(tt.current, target.OS, target.Arch))
				require.Contains(t, string(updated), release.BootstrapName(tt.backfill, target.OS, target.Arch))
			}
		})
	}
}

func TestUpdateManifestRejectsInconsistentCurrentDefaults(t *testing.T) {
	for _, tt := range []struct{ name, installer, latest string }{
		{"mismatched pointers", testInstaller, "v1.0.0"},
		{"invalid latest", testInstaller, "vnot-a-version"},
		{"missing latest", testInstaller, ""},
		{"unprefixed latest", testInstaller, "0.1.0"},
		{"invalid installer version", strings.Replace(testInstaller, "0.1.0", "1..2", 1), "v1..2"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			require.NoError(t, os.WriteFile("install.sh", []byte(tt.installer), 0600))
			require.NoError(t, os.WriteFile("latest-version", []byte(tt.latest), 0600))
			require.Error(t, updateManifest("v1.2.3", publishedManifest("v1.2.3")))
			installer, err := os.ReadFile("install.sh")
			require.NoError(t, err)
			latest, err := os.ReadFile("latest-version")
			require.NoError(t, err)
			require.Equal(t, tt.installer, string(installer))
			require.Equal(t, tt.latest, string(latest))
		})
	}
}
