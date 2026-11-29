// Copyright 2026 PingCAP, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package store

import (
	"errors"
	"fmt"

	"github.com/zalando/go-keyring"
)

const namespace = "ticloud_access_token"
const privateKeyNamespace = "ticloud_api_private_key"

var ErrNotSupported = errors.New("keyring is not supported, you can add `--insecure-storage` to save credentials to config file instead.\n" +
	"Or see https://github.com/zalando/go-keyring#dependencies for more details of keyring dependencies.")

func Get(profile string) (string, error) {
	return get(namespace, profile)
}

func GetPrivateKey(profile string) (string, error) { return get(privateKeyNamespace, profile) }
func SetPrivateKey(profile, value string) error    { return set(privateKeyNamespace, profile, value) }
func DeletePrivateKey(profile string) error        { return remove(privateKeyNamespace, profile) }

func get(service, profile string) (string, error) {
	if err := AssertKeyringSupported(); err != nil {
		return "", err
	}
	val, err := keyring.Get(service, profile)
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return "", err
		}
		return "", fmt.Errorf("failed to load credential: %w", err)
	}
	return val, nil
}

func Set(profile, token string) error {
	return set(namespace, profile, token)
}

func set(service, profile, value string) error {
	if err := AssertKeyringSupported(); err != nil {
		return err
	}
	if err := keyring.Set(service, profile, value); err != nil {
		return fmt.Errorf("failed to set credential: %w", err)
	}
	return nil
}

func Delete(profile string) error {
	return remove(namespace, profile)
}

func remove(service, profile string) error {
	if err := AssertKeyringSupported(); err != nil {
		return err
	}
	if err := keyring.Delete(service, profile); err != nil {
		if !errors.Is(err, keyring.ErrNotFound) {
			return fmt.Errorf("failed to delete credential: %w", err)
		}
	}
	return nil
}
