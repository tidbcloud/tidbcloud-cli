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
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/tidbcloud/tidbcloud-cli/internal/prop"

	"github.com/pelletier/go-toml"
	"github.com/spf13/afero"
	"github.com/spf13/viper"
	"github.com/zalando/go-keyring"
)

// UpdateConfig stages changes without modifying Viper until the file is committed.
func UpdateConfig(update func(*toml.Tree)) error {
	tree, err := toml.TreeFromMap(viper.AllSettings())
	if err != nil {
		return err
	}
	update(tree)
	return WriteConfig(tree)
}

// WriteConfig persists a staged configuration, then publishes it in memory.
func WriteConfig(tree *toml.Tree) error {
	// An upgraded legacy profile has no account marker. Preserve its known
	// spelling before a config switch replaces current-profile and loses it.
	previous := viper.GetString(prop.CurProfile)
	name := strings.ToLower(previous)
	if previous != name && tree.HasPath([]string{name, prop.TokenType}) &&
		tree.GetPath([]string{name, prop.TokenKeyringAccount}) == nil &&
		tree.GetPath([]string{name, prop.AccessToken}) == nil {
		selected := previous
		// An explicit -P may have selected the lowercase legacy account while
		// current-profile still retains a different spelling of the same profile.
		if active := ActiveProfileName(); strings.ToLower(active) == name { //nolint:staticcheck // Match Viper's identity rather than EqualFold's Unicode equivalence.
			selected = active
		}
		account, lookupErr := findStoredOAuthKeyringAccount(oauthKeyringAccounts(selected))
		switch {
		case lookupErr == nil:
			tree.SetPath([]string{name, prop.TokenKeyringAccount}, account)
		case errors.Is(lookupErr, keyring.ErrNotFound):
			tree.SetPath([]string{name, prop.TokenKeyringAccount}, previous)
		case tree.Get(prop.CurProfile) != previous:
			// Do not lose the legacy spelling on a switch when the account
			// cannot be resolved. Ordinary updates can leave it unmarked.
			return fmt.Errorf("failed to resolve previous profile token: %w", lookupErr)
		}
	}
	data, err := tree.ToTomlString()
	if err != nil {
		return err
	}
	// Validate with the same TOML decoder before crossing the file commit point.
	staged := viper.New()
	staged.SetConfigType("toml")
	if err := staged.ReadConfig(strings.NewReader(data)); err != nil {
		return err
	}
	// Preserve configurations mounted through a symlink rather than replacing the link.
	filename, err := filepath.EvalSymlinks(viper.ConfigFileUsed())
	if err != nil {
		return err
	}
	if err := writeConfigFile(afero.NewOsFs(), filename, []byte(data)); err != nil {
		return err
	}
	// Replace overrides too: stale viper.Set values must not resurrect removed tokens.
	settings := tree.ToMap()
	for key := range viper.AllSettings() {
		if _, exists := settings[key]; !exists {
			viper.Set(key, nil)
		}
	}
	for key, value := range settings {
		viper.Set(key, value)
	}
	return viper.ReadConfig(strings.NewReader(data))
}

func writeConfigFile(fs afero.Fs, filename string, data []byte) (err error) {
	mode := os.FileMode(0600)
	if info, statErr := fs.Stat(filename); statErr == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("configuration is not a regular file")
		}
		if info.Mode().Perm()&0200 == 0 {
			return os.ErrPermission
		}
		mode &= info.Mode().Perm()
		// Respect access checks on the original file; rename alone could bypass them.
		existing, err := fs.OpenFile(filename, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		if err := existing.Close(); err != nil {
			return err
		}
	} else if !os.IsNotExist(statErr) {
		return statErr
	}
	file, err := afero.TempFile(fs, filepath.Dir(filename), ".config-*.tmp")
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		_ = file.Close()
		if !committed {
			if cleanupErr := fs.Remove(file.Name()); cleanupErr != nil && !os.IsNotExist(cleanupErr) {
				err = errors.Join(err, fmt.Errorf("failed to remove temporary configuration: %w", cleanupErr))
			}
		}
	}()
	if err = fs.Chmod(file.Name(), mode); err != nil {
		return err
	}
	if _, native := fs.(*afero.OsFs); native {
		if err = protectConfigTempFile(file.Name(), filename); err != nil {
			return err
		}
	}
	n, err := file.Write(data)
	if err != nil {
		return err
	}
	if n != len(data) {
		return io.ErrShortWrite
	}
	if err = file.Sync(); err != nil {
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	if err = fs.Rename(file.Name(), filename); err != nil {
		return err
	}
	committed = true
	return nil
}
