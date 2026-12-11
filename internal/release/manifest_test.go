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
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func fixture(t *testing.T) (Manifest, ed25519.PrivateKey, map[string]ed25519.PublicKey) {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	dir := t.TempDir()
	for _, target := range Targets {
		require.NoError(t, os.WriteFile(filepath.Join(dir, ArchiveName("v1.2.3", target.OS, target.Arch)), []byte("test archive"), 0600))
	}
	var script strings.Builder
	script.WriteString("#!/bin/sh\nversion=\"1.2.3\"\nbootstrap_checksums='\n# BEGIN BOOTSTRAP CHECKSUMS\n")
	for _, target := range BootstrapTargets {
		name := BootstrapName("v1.2.3", target.OS, target.Arch)
		content := []byte("test bootstrap")
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), content, 0600))
		fmt.Fprintf(&script, "%x  %s\n", sha256.Sum256(content), name)
	}
	script.WriteString("# END BOOTSTRAP CHECKSUMS\n'\n")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "install.sh"), []byte(script.String()), 0600))
	m, err := BuildManifest(dir, "v1.2.3", strings.Repeat("a", 40), "test")
	require.NoError(t, err)
	return m, key, map[string]ed25519.PublicKey{"test": pub}
}
func TestManifestAuthentication(t *testing.T) {
	m, key, keys := fixture(t)
	data, sig, err := Sign(m, key, keys)
	require.NoError(t, err)
	got, err := Verify(data, sig, "v1.2.3", keys)
	require.NoError(t, err)
	require.Equal(t, m, got)
	_, err = Verify(append(data, ' '), sig, "v1.2.3", keys)
	require.Error(t, err)
	_, err = Verify(data, nil, "v1.2.3", keys)
	require.Error(t, err)
	_, err = Verify(data, sig, "v1.2.3", nil)
	require.Error(t, err)
	_, err = Verify(data, sig, "v2.0.0", keys)
	require.Error(t, err)
	_, other, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	_, _, err = Sign(m, other, keys)
	require.Error(t, err)
	m.Assets[0].SHA256 = strings.Repeat("0", 64)
	changed, err := json.Marshal(m)
	require.NoError(t, err)
	_, err = Verify(changed, sig, "v1.2.3", keys)
	require.Error(t, err)
}
func TestManifestRejectsInvalidSignedContent(t *testing.T) {
	for _, change := range []func(*Manifest){
		func(m *Manifest) { m.Schema = 2 },
		func(m *Manifest) { m.Version = "v1.2.3/escape" },
		func(m *Manifest) { m.Commit = "wrong" },
		func(m *Manifest) { m.Assets = append(m.Assets, m.Assets[0]) },
		func(m *Manifest) { m.Assets[0].Name = "../ticloud" },
		func(m *Manifest) { m.Assets[0].Size = MaxAssetSize + 1 },
		func(m *Manifest) { m.Assets[0].SHA256 = "invalid" },
		func(m *Manifest) { m.Assets[0].OS = "unsupported" },
	} {
		m, key, keys := fixture(t)
		change(&m)
		data, err := json.Marshal(m)
		require.NoError(t, err)
		_, err = Verify(data, ed25519.Sign(key, data), m.Version, keys)
		require.Error(t, err)
	}
	m, _, _ := fixture(t)
	_, err := m.Asset("linux", "unsupported")
	require.Error(t, err)
	_, err = NormalizeVersion("v1.2.3$(id)")
	require.Error(t, err)
	for _, v := range []string{"1.2.3", "v1.2.3", "v1.2.3-beta.1"} {
		_, err = NormalizeVersion(v)
		require.NoError(t, err)
	}
}
func TestBuildManifestRequiresCompleteRegularAssets(t *testing.T) {
	_, err := BuildManifest(t.TempDir(), "v1.2.3", strings.Repeat("a", 40), "test")
	require.Error(t, err)
	keys, err := TrustedKeys()
	require.NoError(t, err)
	require.NotNil(t, keys)
}
