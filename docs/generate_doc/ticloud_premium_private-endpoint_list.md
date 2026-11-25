## ticloud premium private-endpoint list

List all private endpoint connections and their states

```
ticloud premium private-endpoint list [flags]
```

### Examples

```
  ticloud premium private-endpoint list -c <instance-id>
```

### Options

```
  -c, --cluster-id string   Instance ID. If omitted, select interactively.
  -h, --help                help for list
  -o, --output string       Output format, one of ["human" "json"]. For the complete result, please use json format. (default "json")
```

### Options inherited from parent commands

```
  -D, --debug            Enable debug mode
      --no-color         Disable color output
  -P, --profile string   Profile to use from your configuration file
```

### SEE ALSO

* [ticloud premium private-endpoint](ticloud_premium_private-endpoint.md)	 - Manage private endpoint connections

