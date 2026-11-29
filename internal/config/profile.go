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

package config

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/tidbcloud/tidbcloud-cli/internal/config/store"
	"github.com/tidbcloud/tidbcloud-cli/internal/prop"
	"github.com/tidbcloud/tidbcloud-cli/internal/version"

	"github.com/pelletier/go-toml"
	"github.com/pingcap/log"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

var (
	activeProfile = &Profile{}
)

type Profile struct {
	name string
}

func ValidateProfile(profileName string) error {
	profiles, err := GetAllProfiles()
	if err != nil {
		return err
	}

	if !slices.Contains(profiles, profileName) {
		return fmt.Errorf("profile %s not found", profileName)
	}

	return nil
}

func GetAllProfiles() ([]string, error) {
	s := viper.AllSettings()
	keys := make([]string, 0, len(s))
	// Profile names and global properties are at the same level in the config file, filter out global properties.
	for k := range s {
		if !slices.Contains(prop.GlobalProperties(), k) {
			keys = append(keys, k)
		}
	}

	sort.Strings(keys)
	return keys, nil
}

func SetActiveProfile(name string) {
	if name == "" {
		name = "default"
		err := UpdateConfig(func(tree *toml.Tree) { tree.Set(prop.CurProfile, name) })
		if err != nil {
			log.Debug("failed to save current profile to config file", zap.Error(err))
		}
	}
	activeProfile.name = name
}

func ActiveProfileName() string {
	return activeProfile.name
}

func TelemetryEnabled() bool { return activeProfile.TelemetryEnabled() }
func (p *Profile) TelemetryEnabled() bool {
	// If we're running a dev build, we don't want to send telemetry.
	if version.Version == "dev" {
		return false
	}

	key := fmt.Sprintf("%s.%s", p.name, prop.TelemetryEnabled)
	// Telemetry is disabled by default.
	if !viper.IsSet(key) {
		return false
	}
	return viper.GetBool(key)
}

func GetPublicKey() (publicKey string) { return activeProfile.GetPublicKey() }
func (p *Profile) GetPublicKey() (publicKey string) {
	publicKey = viper.GetString(fmt.Sprintf("%s.%s", p.name, prop.PublicKey))
	return
}

func GetPrivateKey() (privateKey string) { return activeProfile.GetPrivateKey() }
func (p *Profile) GetPrivateKey() (privateKey string) {
	privateKey = viper.GetString(fmt.Sprintf("%s.%s", p.name, prop.PrivateKey))
	return
}

func GetServerlessEndpoint() (apiUrl string) { return activeProfile.GetServerlessEndpoint() }
func (p *Profile) GetServerlessEndpoint() (newApiUrl string) {
	newApiUrl = viper.GetString(fmt.Sprintf("%s.%s", p.name, prop.ServerlessEndpoint))
	return
}

func GetCloudAPIEndpoint() (apiUrl string) { return activeProfile.GetCloudAPIEndpoint() }
func (p *Profile) GetCloudAPIEndpoint() string {
	return viper.GetString(fmt.Sprintf("%s.%s", p.name, prop.CloudAPIEndpoint))
}

func GetCloudAPICACertPath() string { return activeProfile.GetCloudAPICACertPath() }
func (p *Profile) GetCloudAPICACertPath() string {
	return viper.GetString(fmt.Sprintf("%s.%s", p.name, prop.CloudAPICACertPath))
}

func GetIAMEndpoint() (apiUrl string) { return activeProfile.GetIAMEndpoint() }
func (p *Profile) GetIAMEndpoint() string {
	return viper.GetString(fmt.Sprintf("%s.%s", p.name, prop.IAMEndpoint))
}

func GetOAuthEndpoint() (apiUrl string) { return activeProfile.GetOAuthEndpoint() }
func (p *Profile) GetOAuthEndpoint() (newApiUrl string) {
	newApiUrl = viper.GetString(fmt.Sprintf("%s.%s", p.name, prop.OAuthEndpoint))
	if newApiUrl == "" {
		return OAuthEndpoint
	}
	return
}

func GetOAuthClientID() (apiUrl string) { return activeProfile.GetOAuthClientID() }
func (p *Profile) GetOAuthClientID() (clientID string) {
	clientID = viper.GetString(fmt.Sprintf("%s.%s", p.name, prop.OAuthClientID))
	if clientID == "" {
		return ClientID
	}
	return
}

func GetOAuthClientSecret() (apiUrl string) { return activeProfile.GetOAuthClientSecret() }
func (p *Profile) GetOAuthClientSecret() (clientSecret string) {
	clientSecret = viper.GetString(fmt.Sprintf("%s.%s", p.name, prop.OAuthClientSecret))
	if clientSecret == "" {
		return ClientSecret
	}
	return
}

func SaveAccessToken(expireAt time.Time, tokenType string, token string, insecureStorageUsed bool) error {
	return activeProfile.SaveAccessToken(expireAt, tokenType, token, insecureStorageUsed)
}
func (p *Profile) SaveAccessToken(expireAt time.Time, tokenType string, token string, insecureStorageUsed bool) error {
	account := storedOAuthKeyringAccount(p.name)
	tree, err := toml.TreeFromMap(viper.AllSettings())
	if err != nil {
		return err
	}
	profileKey := strings.ToLower(p.name)
	if insecureStorageUsed {
		tree.SetPath([]string{profileKey, prop.AccessToken}, token)
	} else if tree.HasPath([]string{profileKey, prop.AccessToken}) {
		if err := tree.DeletePath([]string{profileKey, prop.AccessToken}); err != nil {
			return err
		}
	}
	if insecureStorageUsed {
		if tree.HasPath([]string{profileKey, prop.TokenKeyringAccount}) {
			if err := tree.DeletePath([]string{profileKey, prop.TokenKeyringAccount}); err != nil {
				return err
			}
		}
	} else {
		tree.SetPath([]string{profileKey, prop.TokenKeyringAccount}, account)
	}
	tree.SetPath([]string{profileKey, prop.TokenExpiredAt}, expireAt)
	tree.SetPath([]string{profileKey, prop.TokenType}, tokenType)
	var next *string
	if !insecureStorageUsed {
		next = &token
	}
	_, err = changeProfileTokens(p.name, account, next, insecureStorageUsed, tree, systemTokenStore(), WriteConfig)
	return err
}

func GetAccessToken() (string, error) {
	return activeProfile.GetAccessToken()
}
func (p *Profile) GetAccessToken() (string, error) {
	token := viper.GetString(fmt.Sprintf("%s.%s", p.name, prop.AccessToken))
	if token != "" {
		return token, nil
	}

	return store.Get(storedOAuthKeyringAccount(p.name))
}

func ValidateToken() error {
	return activeProfile.ValidateToken()
}
func (p *Profile) ValidateToken() error {
	tokenExpiredAt := viper.GetTime(fmt.Sprintf("%s.%s", p.name, prop.TokenExpiredAt))
	if tokenExpiredAt.Before(time.Now()) {
		err := DeleteAccessToken()
		log.Debug("failed to delete access token", zap.Error(err))

		return fmt.Errorf("access token expired, please login again")
	}

	return nil
}

func DeleteAccessToken() error {
	return activeProfile.DeleteAccessToken()
}
func (p *Profile) DeleteAccessToken() error {
	tree, err := toml.TreeFromMap(viper.AllSettings())
	if err != nil {
		return err
	}
	profileKey := strings.ToLower(p.name)
	for _, property := range []string{prop.AccessToken, prop.TokenType, prop.TokenExpiredAt, prop.TokenKeyringAccount} {
		path := []string{profileKey, property}
		if tree.HasPath(path) {
			if err := tree.DeletePath(path); err != nil {
				return err
			}
		}
	}
	_, err = changeProfileTokens(p.name, "", nil, true, tree, systemTokenStore(), WriteConfig)
	return err
}
