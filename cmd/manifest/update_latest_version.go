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
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/hashicorp/go-version"
	"github.com/tidbcloud/tidbcloud-cli/internal/release"
)

var releaseTagPattern = regexp.MustCompile(`^v[0-9][0-9A-Za-z.+-]*$`)

const releaseDownloadBase = "https://github.com/tidbcloud/tidbcloud-cli/releases/download"

func main() {
	tag := os.Getenv("RELEASE_TAG")
	keys, err := release.TrustedKeys()
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	manifest, err := fetchSignedManifest(ctx, &http.Client{Timeout: 2 * time.Minute}, releaseDownloadBase, tag, keys)
	if err != nil {
		log.Fatal(err)
	}
	if err := updateManifest(tag, manifest); err != nil {
		log.Fatal(err)
	}
}

// fetchSignedManifest authenticates public metadata before its hashes are
// proposed as executable trust in main's installer. No API credentials are sent.
func fetchSignedManifest(ctx context.Context, client *http.Client, base, tag string, keys map[string]ed25519.PublicKey) (release.Manifest, error) {
	normalized, err := release.NormalizeVersion(tag)
	if !releaseTagPattern.MatchString(tag) || err != nil || normalized != tag {
		return release.Manifest{}, fmt.Errorf("refusing unsafe release tag")
	}
	if len(keys) == 0 {
		return release.Manifest{}, fmt.Errorf("release signing is not configured")
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return release.Manifest{}, fmt.Errorf("signed metadata downloads require HTTPS")
	}
	transport := *client
	transport.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || req.URL.Hostname() == "" || req.URL.User != nil || len(via) >= 10 {
			return fmt.Errorf("unsafe signed metadata redirect")
		}
		return nil
	}
	fetch := func(name string, limit int64) ([]byte, error) {
		address := strings.TrimSuffix(base, "/") + "/" + url.PathEscape(tag) + "/" + name
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil) //nolint:gosec // Production uses the constant official origin and an allowlisted tag; base is injectable for local TLS tests.
		if err != nil {
			return nil, fmt.Errorf("invalid signed metadata URL")
		}
		response, err := transport.Do(request) //nolint:gosec // The official origin is fixed in main; HTTPS redirects are validated above.
		if err != nil {
			return nil, fmt.Errorf("failed to download signed release metadata")
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("signed metadata download: HTTP status %d", response.StatusCode)
		}
		if response.ContentLength > limit {
			return nil, fmt.Errorf("signed release metadata exceeds size limit")
		}
		data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
		if err != nil {
			return nil, fmt.Errorf("failed to read signed release metadata")
		}
		if int64(len(data)) > limit {
			return nil, fmt.Errorf("signed release metadata exceeds size limit")
		}
		return data, nil
	}
	data, err := fetch(release.ManifestName, release.MaxManifestSize)
	if err != nil {
		return release.Manifest{}, err
	}
	signature, err := fetch(release.SignatureName, ed25519.SignatureSize)
	if err != nil {
		return release.Manifest{}, err
	}
	return release.Verify(data, signature, tag, keys)
}

func updateManifest(tag string, manifest release.Manifest) error {
	return updateManifestFiles(tag, manifest, writeUpdateFile)
}

func updateManifestFiles(tag string, manifest release.Manifest, write func(string, []byte) error) error {
	if !releaseTagPattern.MatchString(tag) || manifest.Version != tag {
		return fmt.Errorf("refusing unsafe or mismatched release tag")
	}
	previous, err := os.ReadFile("install.sh")
	if err != nil {
		return fmt.Errorf("failed to open install.sh: %w", err)
	}
	installedTag, err := release.InstallerVersion(previous)
	if err != nil {
		return err
	}
	current, err := os.ReadFile("latest-version")
	if err != nil {
		return fmt.Errorf("failed to read latest-version: %w", err)
	}
	currentTag := strings.TrimSpace(string(current))
	normalized, err := release.NormalizeVersion(currentTag)
	if err != nil || !releaseTagPattern.MatchString(currentTag) || normalized != currentTag || currentTag != installedTag {
		return fmt.Errorf("installer default and latest-version must contain the same valid release tag")
	}
	candidate, err := version.NewSemver(tag)
	if err != nil {
		return fmt.Errorf("invalid candidate release version")
	}
	active, err := version.NewSemver(currentTag)
	if err != nil {
		return fmt.Errorf("invalid current release version")
	}
	promote := !candidate.LessThan(active)
	var updated []byte
	if promote {
		updated, err = release.UpdateInstallerScript(previous, manifest)
	} else {
		updated, err = release.PinInstallerHashes(previous, manifest)
	}
	if err != nil {
		return err
	}
	if err := write("install.sh", updated); err != nil {
		return err
	}
	if !promote {
		return nil
	}
	if err := write("latest-version", []byte(tag)); err != nil {
		if restoreErr := write("install.sh", previous); restoreErr != nil {
			return errors.Join(err, fmt.Errorf("failed to restore install.sh: %w", restoreErr))
		}
		return err
	}
	return nil
}

func writeUpdateFile(name string, data []byte) error {
	file, err := os.CreateTemp(".", ".release-update-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := file.Chmod(0600); err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), name)
}
