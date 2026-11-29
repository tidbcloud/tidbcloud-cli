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

package nextgen

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/tidbcloud/tidbcloud-cli/internal/flag"
)

const baselineRCUFlag = "baseline-rcu"

func validateCapacityFlags(cmd *cobra.Command) error {
	for _, name := range []string{flag.MaxRCU, baselineRCUFlag} {
		if cmd.Flags().Changed(name) {
			value, err := cmd.Flags().GetInt64(name)
			if err != nil {
				return err
			}
			if value <= 0 {
				return fmt.Errorf("--%s must be greater than zero", name)
			}
		}
	}
	return nil
}
