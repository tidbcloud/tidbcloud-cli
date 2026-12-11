## ticloud essential-v2 private-endpoint service

Get the private link service used to create an endpoint in your cloud account

```
ticloud essential-v2 private-endpoint service [flags]
```

### Examples

```
  ticloud essential-v2 private-endpoint service -c <instance-id>
```

### Options

```
  -c, --cluster-id string   Instance ID. If omitted, select interactively.
  -h, --help                help for service
  -o, --output string       Output format, one of ["human" "json"]. For the complete result, please use json format. (default "json")
```

### Options inherited from parent commands

```
  -D, --debug            Enable debug mode
      --no-color         Disable color output
  -P, --profile string   Profile to use from your configuration file
```

### SEE ALSO

* [ticloud essential-v2 private-endpoint](ticloud_essential-v2_private-endpoint.md)	 - Manage private endpoint connections

