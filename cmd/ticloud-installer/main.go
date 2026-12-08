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
// Command ticloud-installer authenticates and installs a CLI release.
package main

import (
	"context"
	"crypto/ed25519"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/tidbcloud/tidbcloud-cli/internal/installer"
	"github.com/tidbcloud/tidbcloud-cli/internal/release"
	"github.com/tidbcloud/tidbcloud-cli/internal/terminal"
)

const releaseURL = "https://github.com/tidbcloud/tidbcloud-cli/releases/download"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	keys, err := release.TrustedKeys()
	if err == nil {
		err = run(ctx, os.Args[1:], keys, &http.Client{Timeout: 40 * time.Second}, releaseURL, os.Stdout)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, terminal.Sanitize(err.Error()))
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, keys map[string]ed25519.PublicKey, client *http.Client, baseURL string, out io.Writer) error {
	flags := flag.NewFlagSet("ticloud-installer", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	version := flags.String("version", "", "release version")
	parentPID := flags.Int("parent-pid", 0, "calling installer's process ID")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return fmt.Errorf("invalid installer arguments")
	}
	tag, err := release.NormalizeVersion(*version)
	if err != nil {
		return err
	}
	if len(keys) == 0 {
		return fmt.Errorf("release signing is not configured")
	}
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		return fmt.Errorf("automatic installation supports Linux and macOS")
	}
	// A container's installer shell can legitimately be PID 1.
	if *parentPID < 0 {
		return fmt.Errorf("invalid installer parent process")
	}
	mirror := strings.TrimRight(os.Getenv("TICLOUD_MIRRORS"), "/")
	if mirror != "" {
		uri, e := url.Parse(mirror)
		if e != nil || uri.Scheme != "https" || uri.Hostname() == "" || uri.User != nil || uri.RawQuery != "" || uri.ForceQuery || uri.Fragment != "" || strings.HasSuffix(uri.Host, ":") || strings.Contains(mirror, "\\") || strings.ContainsFunc(mirror, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
			return fmt.Errorf("invalid HTTPS archive mirror")
		}
	}
	target, err := installer.InstallationPath()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	stopWatching := watchParent(ctx, *parentPID, cancel)
	defer stopWatching()
	engine := installer.Installer{Client: client, BaseURL: baseURL, ArchiveBaseURL: mirror, Keys: keys, GOOS: runtime.GOOS, Arch: runtime.GOARCH}
	if err := engine.Install(ctx, tag, target); err != nil {
		return err
	}
	fmt.Fprintf(out, "Installed path: %s\nEnsure its directory precedes other ticloud installations in PATH.\n", terminal.Sanitize(target))
	return nil
}

// Legacy clients kill their shell on timeout, rather than its whole process
// group. Observe that original shell even when a subshell launched this process.
func watchParent(ctx context.Context, pid int, cancel context.CancelFunc) func() {
	if pid == 0 {
		return func() {}
	}
	parent, err := os.FindProcess(pid)
	if err != nil {
		cancel()
		return func() {}
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() { _ = parent.Release() }()
		ticker := time.NewTicker(50 * time.Millisecond)
		defer ticker.Stop()
		for {
			if err := parent.Signal(syscall.Signal(0)); err != nil && !errors.Is(err, os.ErrPermission) {
				cancel()
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}
