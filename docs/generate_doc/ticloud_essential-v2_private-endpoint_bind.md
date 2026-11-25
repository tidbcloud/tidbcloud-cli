## ticloud essential-v2 private-endpoint bind

Bind an existing cloud endpoint; acceptance does not mean the connection is ACTIVE

### Synopsis

Bind an existing cloud endpoint; acceptance does not mean the connection is ACTIVE. Use list or describe to wait for ACTIVE before connecting. No automatic retry is performed.

```
ticloud essential-v2 private-endpoint bind [flags]
```

### Examples

```
  ticloud essential-v2 private-endpoint bind -c <instance-id> --endpoint-id <cloud-endpoint-id>
```

### Options

```
  -c, --cluster-id string            Instance ID. If omitted, select interactively.
      --endpoint-id string           Existing cloud endpoint ID (AWS: vpce-...).
  -h, --help                         help for bind
  -o, --output string                Output format, one of ["human" "json"]. For the complete result, please use json format. (default "json")
      --private-domain-name string   Private endpoint domain name (Alibaba Cloud only).
      --private-ip-address string    Private endpoint IPv4 address (Azure only).
```

### Options inherited from parent commands

```
  -D, --debug            Enable debug mode
      --no-color         Disable color output
  -P, --profile string   Profile to use from your configuration file
```

### SEE ALSO

* [ticloud essential-v2 private-endpoint](ticloud_essential-v2_private-endpoint.md)	 - Manage private endpoint connections

