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
package release

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/hashicorp/go-version"
)

const (
	ManifestName          = "release-manifest.json"
	SignatureName         = "release-manifest.sig"
	MaxManifestSize       = 64 << 10
	MaxAssetSize    int64 = 256 << 20
)

// Only administrator-reviewed public keys belong here. No runtime key override.
//
//go:embed trusted-keys.json
var trustedKeysJSON []byte

var tagPattern = regexp.MustCompile(`^v[0-9][0-9A-Za-z.+-]*$`)
var commitPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)
var keyPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)

type Target struct {
	OS   string
	Arch string
}

var Targets = []Target{{"linux", "amd64"}, {"linux", "arm64"}, {"darwin", "amd64"}, {"darwin", "arm64"}, {"windows", "amd64"}}

var BootstrapTargets = []Target{{"linux", "amd64"}, {"linux", "arm64"}, {"darwin", "amd64"}, {"darwin", "arm64"}}

type Asset struct {
	Name   string `json:"name"`
	OS     string `json:"os,omitempty"`
	Arch   string `json:"arch,omitempty"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}
type Manifest struct {
	Schema  int     `json:"schema"`
	Version string  `json:"version"`
	Commit  string  `json:"commit"`
	KeyID   string  `json:"key_id"`
	Assets  []Asset `json:"assets"`
}

func TrustedKeys() (map[string]ed25519.PublicKey, error) {
	var encoded map[string]string
	if err := json.Unmarshal(trustedKeysJSON, &encoded); err != nil {
		return nil, fmt.Errorf("invalid embedded release trust store")
	}
	keys := make(map[string]ed25519.PublicKey, len(encoded))
	for id, value := range encoded {
		key, err := base64.StdEncoding.DecodeString(value)
		if !keyPattern.MatchString(id) || err != nil || len(key) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("invalid embedded release public key")
		}
		keys[id] = ed25519.PublicKey(key)
	}
	return keys, nil
}
func NormalizeVersion(v string) (string, error) {
	tag := "v" + strings.TrimPrefix(strings.TrimSpace(v), "v")
	if !tagPattern.MatchString(tag) {
		return "", fmt.Errorf("invalid release version")
	}
	if _, err := version.NewSemver(tag); err != nil {
		return "", fmt.Errorf("invalid release version")
	}
	return tag, nil
}
func ArchiveName(tag, goos, arch string) string {
	ext := "tar.gz"
	if goos == "windows" {
		ext = "zip"
	}
	return fmt.Sprintf("ticloud_%s_%s_%s.%s", strings.TrimPrefix(tag, "v"), goos, arch, ext)
}

func BootstrapName(tag, goos, arch string) string {
	return fmt.Sprintf("ticloud-installer_%s_%s_%s", strings.TrimPrefix(tag, "v"), goos, arch)
}

func (m Manifest) BootstrapAsset(goos, arch string) (Asset, error) {
	name := BootstrapName(m.Version, goos, arch)
	for _, a := range m.Assets {
		if a.Name == name {
			return a, nil
		}
	}
	return Asset{}, fmt.Errorf("release has no installer for this platform")
}
func (m Manifest) Asset(goos, arch string) (Asset, error) {
	for _, a := range m.Assets {
		if a.OS == goos && a.Arch == arch {
			return a, nil
		}
	}
	return Asset{}, fmt.Errorf("release does not support this platform")
}
func (m Manifest) validate() error {
	tag, err := NormalizeVersion(m.Version)
	if err != nil || tag != m.Version || m.Schema != 1 || !commitPattern.MatchString(m.Commit) || !keyPattern.MatchString(m.KeyID) {
		return fmt.Errorf("invalid release manifest metadata")
	}
	expected := map[string]Target{"install.sh": {}}
	for _, t := range Targets {
		expected[ArchiveName(tag, t.OS, t.Arch)] = t
	}
	for _, t := range BootstrapTargets {
		expected[BootstrapName(tag, t.OS, t.Arch)] = Target{}
	}
	if len(m.Assets) != len(expected) {
		return fmt.Errorf("release manifest has an incomplete asset set")
	}
	for _, a := range m.Assets {
		target, ok := expected[a.Name]
		digest, e := hex.DecodeString(a.SHA256)
		if !ok || a.OS != target.OS || a.Arch != target.Arch || a.Size <= 0 || a.Size > MaxAssetSize || e != nil || len(digest) != sha256.Size {
			return fmt.Errorf("invalid or duplicate release asset")
		}
		delete(expected, a.Name)
	}
	return nil
}
func Verify(data, sig []byte, expectedVersion string, keys map[string]ed25519.PublicKey) (Manifest, error) {
	var m Manifest
	if len(data) > MaxManifestSize || len(sig) != ed25519.SignatureSize {
		return m, fmt.Errorf("invalid release manifest or signature size")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&m); err != nil {
		return Manifest{}, fmt.Errorf("invalid release manifest")
	}
	if err := decoder.Decode(new(interface{})); err != io.EOF {
		return Manifest{}, fmt.Errorf("invalid trailing release manifest content")
	}
	key := keys[m.KeyID]
	if len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, data, sig) {
		return Manifest{}, fmt.Errorf("release signature verification failed: unknown key or invalid signature")
	}
	if err := m.validate(); err != nil {
		return Manifest{}, err
	}
	if m.Version != expectedVersion {
		return Manifest{}, fmt.Errorf("signed release version does not match selected release")
	}
	return m, nil
}
func Sign(m Manifest, key ed25519.PrivateKey, keys map[string]ed25519.PublicKey) ([]byte, []byte, error) {
	if err := m.validate(); err != nil {
		return nil, nil, err
	}
	if len(key) != ed25519.PrivateKeySize || !bytes.Equal(ed25519.NewKeyFromSeed(key[:ed25519.SeedSize]), key) || len(keys[m.KeyID]) != ed25519.PublicKeySize || !bytes.Equal(key.Public().(ed25519.PublicKey), keys[m.KeyID]) {
		return nil, nil, fmt.Errorf("signing key does not match an embedded public key")
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	data = append(data, '\n')
	return data, ed25519.Sign(key, data), nil
}
func BuildManifest(dir, tag, commit, keyID string) (Manifest, error) {
	normalized, err := NormalizeVersion(tag)
	if err != nil {
		return Manifest{}, err
	}
	m := Manifest{Schema: 1, Version: normalized, Commit: commit, KeyID: keyID}
	var assets []Asset
	for _, t := range Targets {
		assets = append(assets, Asset{Name: ArchiveName(normalized, t.OS, t.Arch), OS: t.OS, Arch: t.Arch})
	}
	for _, t := range BootstrapTargets {
		assets = append(assets, Asset{Name: BootstrapName(normalized, t.OS, t.Arch)})
	}
	assets = append(assets, Asset{Name: "install.sh"})
	for _, asset := range assets {
		name := asset.Name
		file := filepath.Join(dir, name)
		info, err := os.Lstat(file)
		if err != nil {
			return Manifest{}, fmt.Errorf("required release asset missing: %s", name)
		}
		if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > MaxAssetSize {
			return Manifest{}, fmt.Errorf("release asset must be a bounded regular file: %s", name)
		}
		f, err := os.Open(file)
		if err != nil {
			return Manifest{}, err
		}
		hash := sha256.New()
		n, err := io.Copy(hash, io.LimitReader(f, MaxAssetSize+1))
		closeErr := f.Close()
		if err != nil {
			return Manifest{}, err
		}
		if closeErr != nil {
			return Manifest{}, closeErr
		}
		if n != info.Size() {
			return Manifest{}, fmt.Errorf("release asset changed while hashing")
		}
		asset.Size = n
		asset.SHA256 = hex.EncodeToString(hash.Sum(nil))
		m.Assets = append(m.Assets, asset)
	}
	if err := m.validate(); err != nil {
		return Manifest{}, err
	}
	script, err := os.ReadFile(filepath.Join(dir, "install.sh"))
	if err != nil {
		return Manifest{}, err
	}
	if err := ValidateInstallerScript(script, m); err != nil {
		return Manifest{}, err
	}
	return m, nil
}
