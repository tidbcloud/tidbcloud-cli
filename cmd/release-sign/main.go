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

// Command release-sign signs public release metadata. It never writes private key material.
package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"

	"github.com/tidbcloud/tidbcloud-cli/internal/release"
)

func main() {
	keys, err := release.TrustedKeys()
	if err == nil {
		err = run(os.Args[1:], keys)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run(args []string, keys map[string]ed25519.PublicKey) error {
	flags := flag.NewFlagSet("release-sign", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	dir := flags.String("dir", "", "artifact directory")
	tag := flags.String("version", "", "release tag")
	commit := flags.String("commit", "", "source commit")
	verify := flags.Bool("verify", false, "verify existing signed outputs and artifact bytes")
	keyID := flags.String("key-id", "", "trusted signing key ID")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("invalid signing arguments")
	}
	if *dir == "" || flags.NArg() != 0 {
		return fmt.Errorf("an artifact directory and named signing arguments are required")
	}
	m, err := release.BuildManifest(*dir, *tag, *commit, *keyID)
	if err != nil {
		return err
	}
	if *verify {
		data, err := readPublicFile(filepath.Join(*dir, release.ManifestName), release.MaxManifestSize)
		if err != nil {
			return err
		}
		sig, err := readPublicFile(filepath.Join(*dir, release.SignatureName), ed25519.SignatureSize)
		if err != nil {
			return err
		}
		got, err := release.Verify(data, sig, m.Version, keys)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(got, m) {
			return fmt.Errorf("signed release no longer matches the artifact bytes or source commit")
		}
		return nil
	}
	encoded := os.Getenv("RELEASE_SIGNING_PRIVATE_KEY")
	key, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(key) != ed25519.PrivateKeySize {
		return fmt.Errorf("RELEASE_SIGNING_PRIVATE_KEY must contain a base64 Ed25519 private key")
	}
	data, sig, err := release.Sign(m, ed25519.PrivateKey(key), keys)
	if err != nil {
		return err
	}
	for _, output := range []struct {
		name string
		data []byte
	}{{release.ManifestName, data}, {release.SignatureName, sig}} {
		f, err := os.OpenFile(filepath.Join(*dir, output.name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return fmt.Errorf("cannot create signing output %s", output.name)
		}
		_, err = f.Write(output.data)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func readPublicFile(name string, limit int64) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("oversized signing metadata")
	}
	return data, nil
}
