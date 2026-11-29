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
	"slices"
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

// An explicit marker wins. Without one, preserve the caller's exact account
// before considering spellings retained by older configurations.
func oauthKeyringAccounts(profile string) []string {
	var accounts []string
	for _, account := range []string{viper.GetString(profile + "." + prop.TokenKeyringAccount), profile,
		viper.GetString(prop.CurProfile), strings.ToLower(profile), ActiveProfileName()} {
		if strings.ToLower(account) == strings.ToLower(profile) && !slices.Contains(accounts, account) { //nolint:staticcheck // Viper distinguishes σ and ς; EqualFold does not.
			accounts = append(accounts, account)
		}
	}
	return accounts
}

// Old logins with an explicit -P could store the token under the lowercase
// account while current-profile kept its original spelling. Only a missing
// preferred account permits fallback; other errors are handled by the caller.
func storedOAuthKeyringAccount(profile string) string {
	accounts := oauthKeyringAccounts(profile)
	if len(accounts) == 1 {
		return accounts[0]
	}
	account, err := findStoredOAuthKeyringAccount(accounts)
	if errors.Is(err, keyring.ErrNotFound) {
		return accounts[0]
	}
	return account
}

func findStoredOAuthKeyringAccount(accounts []string) (string, error) {
	for _, account := range accounts {
		if _, err := store.Get(account); !errors.Is(err, keyring.ErrNotFound) {
			return account, err
		}
	}
	return "", keyring.ErrNotFound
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
	return deleteProfileCredentials(profile, tree, systemTokenStore(), WriteConfig)
}

func deleteProfileCredentials(profile string, tree *toml.Tree, tokens tokenStore, write func(*toml.Tree) error) (bool, error) {
	return changeProfileTokens(profile, "", nil, true, tree, tokens, write)
}

// Update the selected account and remove its known aliases in one transaction.
// Nested changeToken calls restore every earlier change if a later step fails.
func changeProfileTokens(profile, selected string, next *string, allowUnsupported bool, tree *toml.Tree, tokens tokenStore, write func(*toml.Tree) error) (bool, error) {
	names := oauthKeyringAccounts(profile)
	// Case-insensitive backends may map aliases to the selected slot. Remove
	// aliases first, then write the selected credential last so it survives.
	if next != nil {
		index := slices.Index(names, selected)
		if index >= 0 {
			names = append(slices.Delete(names, index, index+1), selected)
		}
	}
	unsupported := false
	var change func(int) error
	change = func(index int) error {
		if index == len(names) {
			return write(tree)
		}
		var token *string
		if names[index] == selected {
			token = next
		}
		u, err := changeToken(names[index], token, allowUnsupported, tree, tokens, func(*toml.Tree) error { return change(index + 1) })
		unsupported = unsupported || u
		return err
	}
	err := change(0)
	return unsupported, err
}
