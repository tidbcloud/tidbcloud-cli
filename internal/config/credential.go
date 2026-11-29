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

	"github.com/tidbcloud/tidbcloud-cli/internal/config/store"

	"github.com/pelletier/go-toml"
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

// changeToken keeps the old credential in memory until the configuration commit.
// This handles returned errors, not process crashes or concurrent CLI writers.
func changeToken(profile string, next *string, allowUnsupported bool, tree *toml.Tree, tokens tokenStore, write func(*toml.Tree) error) (bool, error) {
	previous, readErr := tokens.get(profile)
	if errors.Is(readErr, store.ErrNotSupported) && allowUnsupported {
		return true, write(tree)
	}
	if readErr != nil && !errors.Is(readErr, keyring.ErrNotFound) {
		return false, fmt.Errorf("failed to read previous profile token: %w", readErr)
	}
	restore := func(cause error) error {
		var err error
		if readErr == nil {
			err = tokens.set(profile, previous)
		} else {
			err = tokens.remove(profile)
		}
		if err != nil {
			return errors.Join(cause, fmt.Errorf("failed to restore previous profile token: %w", err))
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
		return false, restore(fmt.Errorf("failed to update profile token: %w", err))
	}
	if err := write(tree); err != nil {
		return false, restore(err)
	}
	return false, nil
}

// DeleteProfile commits the staged profile deletion together with Keyring cleanup.
// The boolean reports an unsupported Keyring so the caller can warn the user.
func DeleteProfile(profile string, tree *toml.Tree) (bool, error) {
	return changeToken(profile, nil, true, tree, systemTokenStore(), WriteConfig)
}
