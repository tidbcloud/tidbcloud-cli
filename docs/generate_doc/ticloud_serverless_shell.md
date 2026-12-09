## ticloud serverless shell

Connect to a TiDB Cloud Serverless cluster

### Synopsis

Connect to a TiDB Cloud Serverless cluster.
The connection forces the [ANSI SQL mode](https://dev.mysql.com/doc/refman/8.0/en/sql-mode.html#sqlmode_ansi) for the session.

```
ticloud serverless shell [flags]
```

### Examples

```
  Connect to a TiDB Cloud Serverless cluster in interactive mode:
  $ ticloud serverless shell

  Connect to a TiDB Cloud Serverless cluster with default user in non-interactive mode:
  $ ticloud serverless shell -c <cluster-id>

  Connect to a serverless cluster with default user and a protected password file:
  $ ticloud serverless shell -c <cluster-id> --password-file /path/to/password-file

  Connect to a serverless cluster with specific user and a protected password file:
  $ ticloud serverless shell -c <cluster-id> -u <user-name> --password-file /path/to/password-file
```

### Options

```
  -c, --cluster-id string      The ID of the cluster.
  -h, --help                   help for shell
      --password string        The password of the user. Command-line values can be exposed in process arguments and shell history; use --password-file for automation or omit both flags for a hidden prompt.
      --password-file string   Read the SQL password from a protected regular file (up to 1 MiB); removes one trailing LF or CRLF. Must differ from SQL stdin. Mutually exclusive with --password.
  -u, --user string            A specific user for login if not using the default user.
```

### Options inherited from parent commands

```
  -D, --debug            Enable debug mode
      --no-color         Disable color output
  -P, --profile string   Profile to use from your configuration file
```

### SEE ALSO

* [ticloud serverless](ticloud_serverless.md)	 - Manage TiDB Cloud Serverless clusters

