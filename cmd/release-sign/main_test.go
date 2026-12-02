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
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidbcloud/tidbcloud-cli/internal/release"
)

func TestSignRelease(t *testing.T) {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	keys := map[string]ed25519.PublicKey{"test": pub}
	dir := t.TempDir()
	for _, target := range release.Targets {
		require.NoError(t, os.WriteFile(filepath.Join(dir, release.ArchiveName("v1.2.3", target.OS, target.Arch)), []byte("synthetic"), 0600))
	}
	var script strings.Builder
	script.WriteString("#!/bin/sh\nversion=\"1.2.3\"\nbootstrap_checksums='\n# BEGIN BOOTSTRAP CHECKSUMS\n")
	for _, target := range release.BootstrapTargets {
		name := release.BootstrapName("v1.2.3", target.OS, target.Arch)
		content := []byte("synthetic bootstrap")
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), content, 0600))
		fmt.Fprintf(&script, "%x  %s\n", sha256.Sum256(content), name)
	}
	script.WriteString("# END BOOTSTRAP CHECKSUMS\n'\n")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "install.sh"), []byte(script.String()), 0600))
	args := []string{"--dir", dir, "--version", "v1.2.3", "--commit", strings.Repeat("a", 40), "--key-id", "test"}
	t.Setenv("RELEASE_SIGNING_PRIVATE_KEY", "not-a-real-key")
	require.Error(t, run(args, keys))
	require.NoFileExists(t, filepath.Join(dir, release.ManifestName))
	t.Setenv("RELEASE_SIGNING_PRIVATE_KEY", base64.StdEncoding.EncodeToString(key))
	require.Error(t, run(args, nil))
	require.NoError(t, run(args, keys))
	data, err := os.ReadFile(filepath.Join(dir, release.ManifestName))
	require.NoError(t, err)
	sig, err := os.ReadFile(filepath.Join(dir, release.SignatureName))
	require.NoError(t, err)
	_, err = release.Verify(data, sig, "v1.2.3", keys)
	require.NoError(t, err)
	require.NotContains(t, string(data), base64.StdEncoding.EncodeToString(key))
	t.Setenv("RELEASE_SIGNING_PRIVATE_KEY", "")
	require.NoError(t, run(append(args, "--verify"), keys))
	require.NoError(t, os.WriteFile(filepath.Join(dir, release.ArchiveName("v1.2.3", "linux", "amd64")), []byte("replaced"), 0600))
	require.Error(t, run(append(args, "--verify"), keys))
	t.Setenv("RELEASE_SIGNING_PRIVATE_KEY", base64.StdEncoding.EncodeToString(key))
	require.ErrorContains(t, run(args, keys), "cannot create signing output")
	unchanged, err := os.ReadFile(filepath.Join(dir, release.ManifestName))
	require.NoError(t, err)
	require.Equal(t, data, unchanged)
}

func TestReleaseProvenance(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("release workflows run on Linux")
	}
	cmd := exec.Command("python3", "-B", filepath.Join("..", "..", "scripts", "test_prepare_signed_release.py"))
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, string(output))
}
