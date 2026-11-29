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
	"strings"

	"github.com/tidbcloud/tidbcloud-cli/internal/config/store"
	"github.com/tidbcloud/tidbcloud-cli/internal/prop"

	"github.com/pelletier/go-toml"
	"github.com/spf13/viper"
	"github.com/zalando/go-keyring"
)

type tokenStore struct {
	get    func(string) (string, error)
	set    func(string, string) error
	remove func(string) error
}

func systemTokenStore() tokenStore {
	return tokenStore{get: store.Get, set: store.Set, remove: store.Delete}
}

func systemPrivateKeyStore() tokenStore {
	return tokenStore{get: store.GetPrivateKey, set: store.SetPrivateKey, remove: store.DeletePrivateKey}
}

// Record the exact Keyring account separately from Viper's case-insensitive
// profile keys so switching profiles cannot lose a legacy account's spelling.
func oauthKeyringAccount(profile string) string {
	account := viper.GetString(profile + "." + prop.TokenKeyringAccount)
	if account != "" && strings.ToLower(account) == strings.ToLower(profile) { //nolint:staticcheck // Viper distinguishes σ and ς; EqualFold does not.
		return account
	}
	return profile
}

// SavePrivateKey stores API secrets in Keyring unless plaintext was explicitly
// requested. The staged tree can also contain a newly created profile.
func SavePrivateKey(profile, value string, insecure bool, tree *toml.Tree) error {
	return savePrivateKey(profile, value, insecure, tree, systemPrivateKeyStore(), WriteConfig)
}

func savePrivateKey(profile, value string, insecure bool, tree *toml.Tree, keys tokenStore, write func(*toml.Tree) error) error {
	profile = strings.ToLower(profile)
	path := []string{profile, prop.PrivateKey}
	marker := []string{profile, prop.PrivateKeyInKeyring}
	wasProtected, _ := tree.GetPath(marker).(bool)
	for _, p := range [][]string{path, marker} {
		if tree.HasPath(p) {
			if err := tree.DeletePath(p); err != nil {
				return err
			}
		}
	}
	var next *string
	if value != "" {
		if insecure {
			tree.SetPath(path, value)
		} else {
			tree.SetPath(marker, true)
			next = &value
		}
	}
	// A legacy plaintext profile has no API secret in this Keyring namespace.
	// Explicit plaintext writes and clearing it must also work on headless hosts.
	if !wasProtected && (insecure || value == "") {
		return write(tree)
	}
	// A protected key must be removed successfully before switching storage or
	// clearing its reference; never silently orphan it on an unsupported host.
	_, err := changeToken(profile, next, false, tree, keys, write)
	return err
}

// changeToken keeps the old credential in memory until the configuration commit.
// This handles returned errors, not process crashes or concurrent CLI writers.
func changeToken(profile string, next *string, allowUnsupported bool, tree *toml.Tree, tokens tokenStore, write func(*toml.Tree) error) (bool, error) {
	previous, readErr := tokens.get(profile)
	if errors.Is(readErr, store.ErrNotSupported) && allowUnsupported {
		return true, write(tree)
	}
	if readErr != nil && !errors.Is(readErr, keyring.ErrNotFound) {
		return false, fmt.Errorf("failed to read previous profile credential: %w", readErr)
	}
	restore := func(cause error) error {
		var err error
		if readErr == nil {
			err = tokens.set(profile, previous)
		} else {
			err = tokens.remove(profile)
		}
		if err != nil {
			return errors.Join(cause, fmt.Errorf("failed to restore previous profile credential: %w", err))
		}
		return cause
	}
	var err error
	if next == nil {
		err = tokens.remove(profile)
	} else {
		err = tokens.set(profile, *next)
	}
	if errors.Is(err, store.ErrNotSupported) {
		if allowUnsupported {
			return true, write(tree)
		}
		return false, err
	}
	if err != nil {
		return false, restore(fmt.Errorf("failed to update profile credential: %w", err))
	}
	if err := write(tree); err != nil {
		return false, restore(err)
	}
	return false, nil
}

// DeleteProfile commits the staged profile deletion together with Keyring cleanup.
// The boolean reports an unsupported Keyring so the caller can warn the user.
func DeleteProfile(profile string, tree *toml.Tree) (bool, error) {
	return deleteProfileCredentials(profile, tree, systemTokenStore(), systemPrivateKeyStore(), WriteConfig)
}

func deleteProfileCredentials(profile string, tree *toml.Tree, tokens, privateKeys tokenStore, write func(*toml.Tree) error) (bool, error) {
	// Viper treats names case-insensitively, while Keyring accounts are exact.
	// Older current-profile values and callers may retain their original case.
	names := []string{strings.ToLower(profile)}
	for _, candidate := range []string{profile, oauthKeyringAccount(profile), viper.GetString(prop.CurProfile), ActiveProfileName()} {
		if strings.ToLower(candidate) != strings.ToLower(profile) { //nolint:staticcheck // Match Viper identity; EqualFold would cross Unicode profiles.
			continue
		}
		found := false
		for _, name := range names {
			if name == candidate {
				found = true
				break
			}
		}
		if !found {
			names = append(names, candidate)
		}
	}
	unsupported := false
	var remove func(int) error
	remove = func(index int) error {
		if index == len(names)*2 {
			return write(tree)
		}
		backend := tokens
		if index >= len(names) {
			backend = privateKeys
		}
		u, err := changeToken(names[index%len(names)], nil, true, tree, backend, func(*toml.Tree) error { return remove(index + 1) })
		unsupported = unsupported || u
		return err
	}
	err := remove(0)
	return unsupported, err
}
