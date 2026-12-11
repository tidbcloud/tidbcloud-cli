## ticloud premium private-endpoint unbind

Unbind a connection; this interrupts traffic and does not delete the endpoint in your cloud account

```
ticloud premium private-endpoint unbind [flags]
```

### Examples

```
  ticloud premium private-endpoint unbind -c <instance-id> --connection-id <connection-id>
```

### Options

```
  -c, --cluster-id string      Instance ID. If omitted, select interactively.
      --connection-id string   TiDB Cloud connection ID returned by private-endpoint list.
      --force                  Unbind without confirmation. Query list or describe to check asynchronous completion.
  -h, --help                   help for unbind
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

