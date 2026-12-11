## ticloud premium

Manage TiDB Cloud Premium instances

### Synopsis

Manage TiDB Cloud Premium instances.

Action-specific flags:

--create

          --baseline-rcu int      The guaranteed baseline RCU for Elastic mode. Specify exactly one of --baseline-rcu or --max-rcu; supported values depend on the service plan. No CLI default.
          --cmek-key-arn string   The AWS or Alibaba Cloud KMS key ARN. Required with --encryption cmek.
      -n, --display-name string   The display name of the instance.
          --encryption string     Dual-layer data encryption, one of ["none" "default-key" "cmek"]. default-key uses the TiDB Cloud default key; no key value is required. (default "none")
          --max-rcu int           The maximum number of Request Capacity Units (RCUs). Default minimum: 5000 RCU; organization-specific limits may differ. No CLI default.
      -o, --output string         Output format, one of ["human" "json"]. For the complete result, please use json format. (default "human")
      -p, --project-id string     The positive decimal project ID (not the project name) in which the instance will be created. If neither --project-id nor --project-name is set, the default TiDB X project is used.
          --project-name string   The exact, case-sensitive name of an accessible project. Must be unique; mutually exclusive with --project-id. Uses the same IAM endpoint as project list.
      -r, --region string         The region ID, for example aws-us-west-2.

--list

      -o, --output string   Output format, one of ["human" "json"]. For the complete result, please use json format. (default "human")

--describe

      -c, --cluster-id string   The ID of the instance.
      -o, --output string       Output format: json. (default "json")

--update

          --baseline-rcu int      The new guaranteed baseline RCU. Selects Elastic mode, replacing an existing max RCU; subject to server restrictions. Omit both capacity flags to preserve capacity.
      -c, --cluster-id string     The ID of the instance.
      -n, --display-name string   The new display name of the instance.
          --max-rcu int           The new maximum RCU. Selects MAX_RCU mode, replacing an existing Elastic baseline; subject to server restrictions.
      -o, --output string         Output format, one of ["human" "json"]. For the complete result, please use json format. (default "human")

--delete

      -c, --cluster-id string     The ID of the instance to delete.
          --confirm-name string   The exact, case-sensitive instance name. Validated against the specified ID, even with --force; skips the interactive prompt.
          --force                 Skip interactive name confirmation. An explicitly supplied --confirm-name is still validated.

```
ticloud premium [flags]
```

### Examples

```
  $ ticloud premium --create --display-name <name> --region <region-id> --max-rcu <max-rcu>
  $ ticloud premium --create --project-id <project-id> --display-name <name> --region <region-id> --max-rcu <max-rcu>
  $ ticloud premium --create --display-name <name> --region <region-id> --baseline-rcu <baseline-rcu>
  $ ticloud premium --list
  $ ticloud premium --describe -c <instance-id>
  $ ticloud premium --update -c <instance-id> --max-rcu <max-rcu>
  $ ticloud premium --update -c <instance-id> --baseline-rcu <baseline-rcu>
  $ ticloud premium --delete -c <instance-id>
  $ ticloud premium --delete -c <instance-id> --confirm-name <instance-name>
  $ ticloud premium public-endpoint enable -c <instance-id>
  $ ticloud premium public-endpoint disable -c <instance-id>
  $ ticloud premium password -c <instance-id>
```

### Options

```
      --create     Create a TiDB Cloud Premium instance.
      --delete     Delete a TiDB Cloud Premium instance.
      --describe   Describe a TiDB Cloud Premium instance.
  -h, --help       help for premium
      --list       List TiDB Cloud Premium instances.
      --update     Update a TiDB Cloud Premium instance.
```

### Options inherited from parent commands

```
  -D, --debug            Enable debug mode
      --no-color         Disable color output
  -P, --profile string   Profile to use from your configuration file
```

### SEE ALSO

* [ticloud](ticloud.md)	 - CLI tool to manage TiDB Cloud
* [ticloud premium cmek](ticloud_premium_cmek.md)	 - Configure customer-managed encryption for Premium instances
* [ticloud premium password](ticloud_premium_password.md)	 - Reset the root password of a TiDB Cloud Premium instance
* [ticloud premium private-endpoint](ticloud_premium_private-endpoint.md)	 - Manage private endpoint connections
* [ticloud premium public-endpoint](ticloud_premium_public-endpoint.md)	 - Manage the public endpoint of a TiDB Cloud Premium instance
* [ticloud premium region](ticloud_premium_region.md)	 - List regions available for TiDB Cloud Premium
* [ticloud premium shell](ticloud_premium_shell.md)	 - Connect to a TiDB Cloud Premium instance through a public or private endpoint

