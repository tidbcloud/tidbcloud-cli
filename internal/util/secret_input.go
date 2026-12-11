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

package util

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/mattn/go-isatty"
)

// ReadSecretFile reads a regular file without including its contents in errors.
// Password input must be separate from stdin, which the SQL shell consumes.
func ReadSecretFile(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("cannot access password file")
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("password file must be a regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("cannot open password file")
	}
	defer file.Close()
	info, err = file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("password file must be a regular file")
	}
	// A separate descriptor can still refer to SQL stdin via a path, symlink,
	// hard link, or /dev/stdin. Do not let the shell execute the password as SQL.
	if input, err := os.Stdin.Stat(); err == nil && os.SameFile(info, input) {
		return "", fmt.Errorf("password file must be different from SQL stdin")
	}
	return readSecret(file)
}

// ReadSecretStdin requires a pipe or redirected file to avoid echoing typed input.
func ReadSecretStdin(reader io.Reader) (string, error) {
	if input, ok := reader.(interface{ Fd() uintptr }); ok {
		if isatty.IsTerminal(input.Fd()) || isatty.IsCygwinTerminal(input.Fd()) {
			return "", fmt.Errorf("--private-key-stdin requires a pipe or file; omit it to use hidden interactive input")
		}
	}
	return readSecret(reader)
}

func readSecret(reader io.Reader) (string, error) {
	const maxInput = 1 << 20
	data, err := io.ReadAll(io.LimitReader(reader, maxInput+1))
	if err != nil {
		return "", fmt.Errorf("failed to read secret input")
	}
	if len(data) > maxInput {
		return "", fmt.Errorf("secret input exceeds 1 MiB")
	}
	// Preserve whitespace and remove only one shell/file line ending.
	value := string(data)
	if strings.HasSuffix(value, "\r\n") {
		return strings.TrimSuffix(value, "\r\n"), nil
	}
	return strings.TrimSuffix(value, "\n"), nil
}
