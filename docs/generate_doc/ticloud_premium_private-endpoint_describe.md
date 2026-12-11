## ticloud premium private-endpoint describe

Describe a private endpoint connection

```
ticloud premium private-endpoint describe [flags]
```

### Examples

```
  ticloud premium private-endpoint describe -c <instance-id> --connection-id <connection-id>
```

### Options

```
  -c, --cluster-id string      Instance ID. If omitted, select interactively.
      --connection-id string   TiDB Cloud connection ID returned by private-endpoint list.
  -h, --help                   help for describe
  -o, --output string          Output format, one of ["human" "json"]. For the complete result, please use json format. (default "json")
```

### Options inherited from parent commands

```
  -D, --debug            Enable debug mode
      --no-color         Disable color output
  -P, --profile string   Profile to use from your configuration file
```

### SEE ALSO

* [ticloud premium private-endpoint](ticloud_premium_private-endpoint.md)	 - Manage private endpoint connections

