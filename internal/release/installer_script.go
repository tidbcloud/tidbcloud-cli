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
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
)

var (
	installerVersionAssignment = regexp.MustCompile(`(?m)^version=`)
	installerVersionLine       = regexp.MustCompile(`(?m)^version="[0-9][0-9A-Za-z.+-]*"$`)
	installerHashBlock         = regexp.MustCompile(`(?ms)^bootstrap_checksums='\n# BEGIN BOOTSTRAP CHECKSUMS\n(.*?)# END BOOTSTRAP CHECKSUMS\n'$`)
	bootstrapFilename          = regexp.MustCompile(`^ticloud-installer_([0-9][0-9A-Za-z.+-]*)_(linux|darwin)_(amd64|arm64)$`)
)

type installerHash struct{ name, digest string }

type installerScript struct {
	block  []int
	hashes []installerHash
}

func parseInstallerScript(source []byte) (installerScript, error) {
	if len(installerVersionAssignment.FindAllIndex(source, -1)) != 1 || len(installerVersionLine.FindAllIndex(source, -1)) != 1 {
		return installerScript{}, fmt.Errorf("install.sh must contain exactly one version assignment")
	}
	text := string(source)
	blocks := installerHashBlock.FindAllSubmatchIndex(source, -1)
	if len(blocks) != 1 || strings.Count(text, "# BEGIN BOOTSTRAP CHECKSUMS") != 1 || strings.Count(text, "# END BOOTSTRAP CHECKSUMS") != 1 || strings.Count(text, "bootstrap_checksums='") != 1 {
		return installerScript{}, fmt.Errorf("install.sh must contain exactly one bootstrap checksum block")
	}
	block := blocks[0]
	result := installerScript{block: block}
	seen := map[string]bool{}
	for _, line := range strings.Split(text[block[2]:block[3]], "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return installerScript{}, fmt.Errorf("invalid installer bootstrap checksum record")
		}
		digest, err := hex.DecodeString(fields[0])
		matches := bootstrapFilename.FindStringSubmatch(fields[1])
		if err != nil || len(digest) != 32 || len(matches) != 4 {
			return installerScript{}, fmt.Errorf("invalid installer bootstrap checksum record")
		}
		if _, err := NormalizeVersion(matches[1]); err != nil || seen[fields[1]] {
			return installerScript{}, fmt.Errorf("invalid or duplicate installer bootstrap checksum record")
		}
		seen[fields[1]] = true
		result.hashes = append(result.hashes, installerHash{name: fields[1], digest: strings.ToLower(fields[0])})
	}
	return result, nil
}

// InstallerVersion returns the validated default tag of a reviewed installer.
func InstallerVersion(source []byte) (string, error) {
	if _, err := parseInstallerScript(source); err != nil {
		return "", err
	}
	assignment := string(installerVersionLine.Find(source))
	value := strings.TrimSuffix(strings.TrimPrefix(assignment, "version=\""), "\"")
	return NormalizeVersion(value)
}

// UpdateInstallerScript pins authenticated helper hashes and advances the
// installer's default version. Callers decide whether promotion is appropriate.
func UpdateInstallerScript(source []byte, m Manifest) ([]byte, error) {
	updated, err := PinInstallerHashes(source, m)
	if err != nil {
		return nil, err
	}
	return installerVersionLine.ReplaceAllLiteral(updated, []byte("version=\""+strings.TrimPrefix(m.Version, "v")+"\"")), nil
}

// PinInstallerHashes adds trusted historical versions without changing the
// installer's default. Previously reviewed helper hashes remain available.
func PinInstallerHashes(source []byte, m Manifest) ([]byte, error) {
	if err := m.validate(); err != nil {
		return nil, err
	}
	script, err := parseInstallerScript(source)
	if err != nil {
		return nil, err
	}
	current := map[string]string{}
	var next []installerHash
	for _, target := range BootstrapTargets {
		asset, err := m.BootstrapAsset(target.OS, target.Arch)
		if err != nil {
			return nil, err
		}
		current[asset.Name] = strings.ToLower(asset.SHA256)
		next = append(next, installerHash{name: asset.Name, digest: strings.ToLower(asset.SHA256)})
	}
	var body strings.Builder
	for _, entry := range script.hashes {
		if _, replace := current[entry.name]; !replace {
			fmt.Fprintf(&body, "%s  %s\n", entry.digest, entry.name)
		}
	}
	for _, entry := range next {
		fmt.Fprintf(&body, "%s  %s\n", entry.digest, entry.name)
	}
	updated := make([]byte, 0, len(source)+body.Len())
	updated = append(updated, source[:script.block[2]]...)
	updated = append(updated, body.String()...)
	updated = append(updated, source[script.block[3]:]...)
	return updated, nil
}

// ValidateInstallerScript prevents publishing a signed installer that cannot
// authenticate the exact bootstrap helpers included in the same manifest.
func ValidateInstallerScript(source []byte, m Manifest) error {
	if err := m.validate(); err != nil {
		return err
	}
	script, err := parseInstallerScript(source)
	if err != nil {
		return err
	}
	expected := "version=\"" + strings.TrimPrefix(m.Version, "v") + "\""
	if string(installerVersionLine.Find(source)) != expected {
		return fmt.Errorf("installer version does not match signed release")
	}
	hashes := map[string]string{}
	for _, entry := range script.hashes {
		hashes[entry.name] = entry.digest
	}
	for _, target := range BootstrapTargets {
		asset, err := m.BootstrapAsset(target.OS, target.Arch)
		if err != nil {
			return err
		}
		if hashes[asset.Name] != strings.ToLower(asset.SHA256) {
			return fmt.Errorf("installer bootstrap checksum does not match signed release")
		}
	}
	return nil
}
