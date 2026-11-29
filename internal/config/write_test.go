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

package config

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/pelletier/go-toml"
	"github.com/spf13/afero"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

type failingConfigFS struct {
	afero.Fs
	fail string
}

type failingConfigFile struct {
	afero.File
	fail string
}

var errConfigIO = errors.New("injected config I/O failure")

func (f failingConfigFS) OpenFile(name string, flag int, perm os.FileMode) (afero.File, error) {
	if f.fail == "create" && flag&os.O_EXCL != 0 {
		return nil, errConfigIO
	}
	file, err := f.Fs.OpenFile(name, flag, perm)
	if err != nil {
		return nil, err
	}
	if flag&os.O_EXCL != 0 {
		return failingConfigFile{File: file, fail: f.fail}, nil
	}
	return file, nil
}
func (f failingConfigFS) Chmod(name string, mode os.FileMode) error {
	if f.fail == "chmod" {
		return errConfigIO
	}
	return f.Fs.Chmod(name, mode)
}

func (f failingConfigFS) Rename(source, destination string) error {
	if f.fail == "rename" {
		return errConfigIO
	}
	return f.Fs.Rename(source, destination)
}
func (f failingConfigFile) Write(data []byte) (int, error) {
	if f.fail == "write" {
		n, _ := f.File.Write(data[:len(data)/2])
		return n, errConfigIO
	}
	if f.fail == "short write" {
		return len(data) - 1, nil
	}
	return f.File.Write(data)
}
func (f failingConfigFile) Sync() error {
	if f.fail == "sync" {
		return errConfigIO
	}
	return f.File.Sync()
}
func (f failingConfigFile) Close() error {
	err := f.File.Close()
	if f.fail == "close" {
		return errConfigIO
	}
	return err
}

func TestWriteConfigFilePreservesOriginalOnFailure(t *testing.T) {
	for _, failure := range []string{"create", "chmod", "write", "short write", "sync", "close", "rename"} {
		t.Run(failure, func(t *testing.T) {
			fs := afero.NewMemMapFs()
			require.NoError(t, fs.MkdirAll("/config", 0700))
			before := []byte("[test]\nprivate-key = \"old-private\"\n")
			require.NoError(t, afero.WriteFile(fs, "/config/config.toml", before, 0600))
			err := writeConfigFile(failingConfigFS{Fs: fs, fail: failure}, "/config/config.toml", []byte("[test]\nprivate-key = \"new-private\"\n"))
			if failure == "short write" {
				require.ErrorIs(t, err, io.ErrShortWrite)
			} else {
				require.ErrorIs(t, err, errConfigIO)
			}
			after, err := afero.ReadFile(fs, "/config/config.toml")
			require.NoError(t, err)
			require.Equal(t, before, after)
			entries, err := afero.ReadDir(fs, "/config")
			require.NoError(t, err)
			require.Len(t, entries, 1, "failed writes must not leave credentials in temporary files")
		})
	}
}

func TestWriteConfigFileReplacesWithoutTruncatingOldFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	before := []byte("old-private-key")
	require.NoError(t, os.WriteFile(path, before, 0600))
	var old *os.File
	if runtime.GOOS != "windows" {
		var err error
		old, err = os.Open(path)
		require.NoError(t, err)
		defer old.Close()
	}
	require.NoError(t, writeConfigFile(afero.NewOsFs(), path, []byte("new-private-key")))
	after, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "new-private-key", string(after))
	if runtime.GOOS != "windows" {
		oldData, err := io.ReadAll(old)
		require.NoError(t, err)
		require.Equal(t, before, oldData, "existing readers must not observe a truncated original")
		info, err := os.Stat(path)
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0600), info.Mode().Perm())
	}
}

func TestUpdateConfigStagesMemoryUntilCommit(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	path := filepath.Join(t.TempDir(), "config.toml")
	before := []byte("current-profile = \"test\"\n[test]\nprivate-key = \"old-private\"\n")
	require.NoError(t, os.WriteFile(path, before, 0600))
	viper.SetConfigFile(path)
	require.NoError(t, viper.ReadInConfig())
	// An existing Viper override must not leak the attempted update on failure.
	viper.Set("test.private-key", "old-private")
	require.NoError(t, os.Chmod(path, 0400))
	t.Cleanup(func() { _ = os.Chmod(path, 0600) })
	err := UpdateConfig(func(tree *toml.Tree) { tree.SetPath([]string{"test", "private-key"}, "new-private") })
	require.ErrorIs(t, err, os.ErrPermission)
	require.Equal(t, "old-private", viper.GetString("test.private-key"))
	after, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, before, after)
	require.NoError(t, os.Chmod(path, 0600))
	require.NoError(t, UpdateConfig(func(tree *toml.Tree) { tree.SetPath([]string{"test", "private-key"}, "new-private") }))
	require.Equal(t, "new-private", viper.GetString("test.private-key"))
	require.Equal(t, "test", viper.GetString("current-profile"))
	persisted := viper.New()
	persisted.SetConfigFile(path)
	require.NoError(t, persisted.ReadInConfig())
	require.Equal(t, "new-private", persisted.GetString("test.private-key"))
}

func TestWriteConfigPreservesSymlink(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	dir := t.TempDir()
	target := filepath.Join(dir, "target.toml")
	link := filepath.Join(dir, "config.toml")
	require.NoError(t, os.WriteFile(target, []byte("[test]\nprivate-key = \"old-private\"\n"), 0600))
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	viper.SetConfigFile(link)
	require.NoError(t, viper.ReadInConfig())
	require.NoError(t, UpdateConfig(func(tree *toml.Tree) { tree.SetPath([]string{"test", "private-key"}, "new-private") }))
	info, err := os.Lstat(link)
	require.NoError(t, err)
	require.NotZero(t, info.Mode()&os.ModeSymlink)
	persisted := viper.New()
	persisted.SetConfigFile(target)
	require.NoError(t, persisted.ReadInConfig())
	require.Equal(t, "new-private", persisted.GetString("test.private-key"))
}
