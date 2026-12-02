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

package upgrade

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/tidbcloud/tidbcloud-cli/internal/config"
	"github.com/tidbcloud/tidbcloud-cli/internal/release"
)

type updater struct {
	client  *http.Client
	baseURL string
	keys    map[string]ed25519.PublicKey
	goos    string
	arch    string
}

// Retain the installer's destination instead of requiring write access to the
// running executable, which may be a separately managed system installation.
func installationPath() (string, error) {
	home := os.Getenv("TICLOUD_HOME")
	if home == "" {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		home = filepath.Join(userHome, config.HomePath)
	}
	return filepath.Abs(filepath.Join(home, "bin", "ticloud"))
}

func downloadAndInstallRelease(ctx context.Context, v string) (string, error) {
	tag, err := release.NormalizeVersion(v)
	if err != nil {
		return "", err
	}
	keys, err := release.TrustedKeys()
	if err != nil {
		return "", err
	}
	if len(keys) == 0 {
		return "", fmt.Errorf("release signing is not configured; install a trusted CLI distribution")
	}
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		return "", fmt.Errorf("automatic upgrade is supported on Linux and macOS; install this platform's signed package manually")
	}
	target, err := installationPath()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	u := updater{client: &http.Client{Timeout: 2 * time.Minute}, baseURL: releaseDownloadURL, keys: keys, goos: runtime.GOOS, arch: runtime.GOARCH}
	if err := u.install(ctx, tag, target); err != nil {
		return "", err
	}
	return target, nil
}

// fetch never attaches API credentials or prints URL-bearing transport errors.
func (u updater) fetch(ctx context.Context, tag, name string, limit int64, w io.Writer) error {
	uri := u.baseURL + "/" + url.PathEscape(tag) + "/" + url.PathEscape(name)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, uri, nil)
	if err != nil {
		return fmt.Errorf("invalid release asset URL")
	}
	if request.URL.Scheme != "https" || request.URL.Hostname() == "" {
		return fmt.Errorf("release downloads require HTTPS")
	}
	client := *u.client
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || req.URL.Hostname() == "" || len(via) >= 10 {
			return fmt.Errorf("unsafe release download redirect")
		}
		return nil
	}
	resp, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("failed to download release asset %s", name)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: HTTP status %d", name, resp.StatusCode)
	}
	if resp.ContentLength > limit {
		return fmt.Errorf("release asset %s exceeds size limit", name)
	}
	n, err := io.Copy(w, io.LimitReader(resp.Body, limit+1))
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("failed to read release asset %s", name)
	}
	if n > limit {
		return fmt.Errorf("release asset %s exceeds size limit", name)
	}
	return nil
}
func (u updater) install(ctx context.Context, v, target string) error {
	tag, err := release.NormalizeVersion(v)
	if err != nil {
		return err
	}
	if len(u.keys) == 0 {
		return fmt.Errorf("release signing is not configured")
	}
	info, err := os.Lstat(target)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("upgrade destination must be a regular file")
	}
	var data, sig bytes.Buffer
	if err = u.fetch(ctx, tag, release.ManifestName, release.MaxManifestSize, &data); err != nil {
		return err
	}
	if err = u.fetch(ctx, tag, release.SignatureName, ed25519.SignatureSize, &sig); err != nil {
		return err
	}
	manifest, err := release.Verify(data.Bytes(), sig.Bytes(), tag, u.keys)
	if err != nil {
		return err
	}
	asset, err := manifest.Asset(u.goos, u.arch)
	if err != nil {
		return err
	}
	if u.goos != "linux" && u.goos != "darwin" {
		return fmt.Errorf("unsupported automatic upgrade platform")
	}
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(filepath.Dir(target), ".ticloud-upgrade-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	archive := filepath.Join(stage, "archive.tar.gz")
	f, err := os.OpenFile(archive, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	hash := sha256.New()
	err = u.fetch(ctx, tag, asset.Name, asset.Size, io.MultiWriter(f, hash))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	stat, err := os.Stat(archive)
	if err != nil {
		return err
	}
	if stat.Size() != asset.Size || hex.EncodeToString(hash.Sum(nil)) != strings.ToLower(asset.SHA256) {
		return fmt.Errorf("release archive size or checksum verification failed")
	}
	binary := filepath.Join(stage, "ticloud")
	if err = extractBinary(archive, binary); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	// Staging in the destination directory keeps replacement on one filesystem.
	// Rename is the commit point: failures before it preserve the old executable.
	return os.Rename(binary, target)
}

func extractBinary(archive, destination string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("invalid release archive")
	}
	defer gz.Close()
	limited := &io.LimitedReader{R: gz, N: 2*release.MaxAssetSize + 1}
	reader := tar.NewReader(limited)
	found := false
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("invalid release archive entry")
		}
		if strings.Contains(header.Name, "\\") || path.IsAbs(header.Name) {
			return fmt.Errorf("unsafe release archive path")
		}
		for _, part := range strings.Split(header.Name, "/") {
			if part == ".." {
				return fmt.Errorf("unsafe release archive path")
			}
		}
		if header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeDir {
			return fmt.Errorf("release archive contains a link or special file")
		}
		if path.Clean(header.Name) != "ticloud" {
			continue
		}
		if found || header.Typeflag != tar.TypeReg || header.Size <= 0 || header.Size > release.MaxAssetSize {
			return fmt.Errorf("invalid or duplicate CLI binary in release archive")
		}
		found = true
		binary, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		n, copyErr := io.CopyN(binary, reader, header.Size)
		if copyErr == nil && n != header.Size {
			copyErr = io.ErrUnexpectedEOF
		}
		if copyErr == nil {
			copyErr = binary.Chmod(0755)
		}
		if copyErr == nil {
			copyErr = binary.Sync()
		}
		closeErr := binary.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	if limited.N <= 0 || !found {
		return fmt.Errorf("release archive exceeds extraction limit or has no CLI binary")
	}
	return nil
}
