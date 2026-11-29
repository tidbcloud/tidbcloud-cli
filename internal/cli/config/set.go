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
	"slices"
	"strings"

	"github.com/tidbcloud/tidbcloud-cli/internal"
	"github.com/tidbcloud/tidbcloud-cli/internal/config"
	"github.com/tidbcloud/tidbcloud-cli/internal/prop"
	"github.com/tidbcloud/tidbcloud-cli/internal/redact"
	"github.com/tidbcloud/tidbcloud-cli/internal/util"

	"github.com/fatih/color"
	"github.com/juju/errors"
	"github.com/pelletier/go-toml"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func SetCmd(h *internal.Helper) *cobra.Command {
	var insecureStorage bool
	var setCmd = &cobra.Command{
		Use:   "set <property-name> <value>",
		Short: "Configure specific properties of the active profile",
		Long: fmt.Sprintf(`Configure specific properties of the active profile.
Available properties : %v.

If using -P flag, the config in the specific profile will be set.
If not, the config in the active profile will be set`, prop.ProfileProperties()),
		Example: fmt.Sprintf(`  Set the value of the public-key in active profile:
  $ %[1]s config set public-key <public-key>

  Set the value of the public-key in the specific profile "test":
  $ %[1]s config set public-key <public-key> -P test`, config.CliName),
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			propertyName := args[0]
			value := args[1]
			if insecureStorage && propertyName != prop.PrivateKey {
				return fmt.Errorf("--insecure-storage applies only to private-key")
			}

			var res string
			if slices.Contains(prop.ProfileProperties(), propertyName) {
				curP := config.ActiveProfileName()
				if curP == "" {
					return fmt.Errorf("no profile is configured, please use `config create` to create a profile")
				}

				if propertyName == prop.IAMEndpoint || propertyName == prop.ServerlessEndpoint || propertyName == prop.OAuthEndpoint {
					_, err := prop.ValidateApiUrl(value)
					if err != nil {
						return err
					}
				}
				var err error
				if propertyName == prop.PrivateKey {
					var tree *toml.Tree
					tree, err = toml.TreeFromMap(viper.AllSettings())
					if err == nil {
						err = config.SavePrivateKey(curP, value, insecureStorage, tree)
					}
				} else {
					err = config.UpdateConfig(func(tree *toml.Tree) { tree.SetPath([]string{strings.ToLower(curP), propertyName}, value) })
				}
				if err != nil {
					return errors.Trace(err)
				}
				res = fmt.Sprintf("Set profile `%s` property `%s` to value `%s` successfully", curP, propertyName, redact.Value(propertyName, value))
			} else {
				return fmt.Errorf("unrecognized property `%s`, use `config set --help` to find available properties", propertyName)
			}

			fmt.Fprintln(h.IOStreams.Out, color.GreenString(util.SanitizeTerminalText(res)))
			return nil
		},
	}
	setCmd.Flags().BoolVar(&insecureStorage, "insecure-storage", false, "Save the API private key in plain text instead of Keyring.")

	return setCmd
}
