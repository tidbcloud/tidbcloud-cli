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
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type secretErrorReader struct{}

func (secretErrorReader) Read([]byte) (int, error) { return 0, errors.New("sensitive-reader-content") }

func TestReadSecretStdin(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"", ""}, {" s e c r e t \r\n", " s e c r e t "}, {"secret\n", "secret"},
		{"secret\n\n", "secret\n"}, {"secret\r", "secret\r"}, {strings.Repeat("x", 1<<20), strings.Repeat("x", 1<<20)},
	} {
		got, err := ReadSecretStdin(strings.NewReader(tc.input))
		require.NoError(t, err)
		require.Equal(t, tc.want, got)
	}
	_, err := ReadSecretStdin(strings.NewReader(strings.Repeat("x", (1<<20)+1)))
	require.ErrorContains(t, err, "1 MiB")
	_, err = ReadSecretStdin(secretErrorReader{})
	require.Error(t, err)
	require.NotContains(t, err.Error(), "sensitive-reader-content")
}

func TestReadSecretFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "password")
	require.NoError(t, os.WriteFile(path, []byte(" whitespace password \r\n"), 0600))
	got, err := ReadSecretFile(path)
	require.NoError(t, err)
	require.Equal(t, " whitespace password ", got)
	require.NoError(t, os.WriteFile(path, nil, 0600))
	got, err = ReadSecretFile(path)
	require.NoError(t, err)
	require.Empty(t, got)
	for _, invalid := range []string{dir, filepath.Join(dir, "missing"), ""} {
		_, err := ReadSecretFile(invalid)
		require.Error(t, err)
	}
	require.NoError(t, os.WriteFile(path, []byte(strings.Repeat("x", (1<<20)+1)), 0600))
	_, err = ReadSecretFile(path)
	require.ErrorContains(t, err, "1 MiB")
}

func TestReadSecretFileRejectsSQLStdin(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "password")
	require.NoError(t, err)
	defer file.Close()
	_, err = file.WriteString("do-not-execute-secret\n")
	require.NoError(t, err)
	_, err = file.Seek(0, 0)
	require.NoError(t, err)
	oldStdin := os.Stdin
	os.Stdin = file
	t.Cleanup(func() { os.Stdin = oldStdin })
	_, err = ReadSecretFile(file.Name())
	require.ErrorContains(t, err, "SQL stdin")
	pos, err := file.Seek(0, 1)
	require.NoError(t, err)
	require.Zero(t, pos, "must reject before consuming input")
	alias := filepath.Join(t.TempDir(), "password-alias")
	if err := os.Link(file.Name(), alias); err == nil {
		_, err = ReadSecretFile(alias)
		require.ErrorContains(t, err, "SQL stdin")
	}
}
