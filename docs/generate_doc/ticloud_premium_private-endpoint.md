## ticloud premium private-endpoint

Manage private endpoint connections

### Synopsis

Bind an endpoint already created in your cloud account to an instance. Cloud endpoint creation, DNS and network configuration remain your responsibility. Availability depends on the service plan, cloud and region.

```
ticloud premium private-endpoint [flags]
```

### Options

```
  -h, --help   help for private-endpoint
```

### Options inherited from parent commands

```
  -D, --debug            Enable debug mode
      --no-color         Disable color output
  -P, --profile string   Profile to use from your configuration file
```

### SEE ALSO

* [ticloud premium](ticloud_premium.md)	 - Manage TiDB Cloud Premium instances
* [ticloud premium private-endpoint bind](ticloud_premium_private-endpoint_bind.md)	 - Bind an existing cloud endpoint; acceptance does not mean the connection is ACTIVE
* [ticloud premium private-endpoint describe](ticloud_premium_private-endpoint_describe.md)	 - Describe a private endpoint connection
* [ticloud premium private-endpoint list](ticloud_premium_private-endpoint_list.md)	 - List all private endpoint connections and their states
* [ticloud premium private-endpoint service](ticloud_premium_private-endpoint_service.md)	 - Get the private link service used to create an endpoint in your cloud account
* [ticloud premium private-endpoint unbind](ticloud_premium_private-endpoint_unbind.md)	 - Unbind a connection; this interrupts traffic and does not delete the endpoint in your cloud account

