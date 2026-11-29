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
	"fmt"
	"strings"

	"github.com/pelletier/go-toml"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/tidbcloud/tidbcloud-cli/internal"
	"github.com/tidbcloud/tidbcloud-cli/internal/config"
	"github.com/tidbcloud/tidbcloud-cli/internal/prop"
	"github.com/tidbcloud/tidbcloud-cli/internal/util"
)

// MigrateCmd moves a legacy key without putting it in process arguments.
func MigrateCmd(h *internal.Helper) *cobra.Command {
	return &cobra.Command{
		Use:   "migrate [profile-name]",
		Short: "Move a legacy API private key from configuration to Keyring",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			profile := config.ActiveProfileName()
			if len(args) == 1 {
				profile = args[0]
			}
			profile = strings.ToLower(profile)
			if err := config.ValidateProfile(profile); err != nil {
				return err
			}
			path := profile + "." + prop.PrivateKey
			if viper.GetBool(profile + "." + prop.PrivateKeyInKeyring) {
				fmt.Fprintln(h.IOStreams.Out, "API private key is already configured to use Keyring")
				return nil
			}
			key := viper.GetString(path)
			if key == "" {
				return fmt.Errorf("profile has no plaintext API private key to migrate")
			}
			tree, err := toml.TreeFromMap(viper.AllSettings())
			if err != nil {
				return err
			}
			if err := config.SavePrivateKey(profile, key, false, tree); err != nil {
				return err
			}
			fmt.Fprintf(h.IOStreams.Out, "API private key for profile %s migrated to Keyring\n", util.SanitizeTerminalText(profile))
			return nil
		},
	}
}
