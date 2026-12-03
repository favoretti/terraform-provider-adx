# Azure Data Explorer Provider

Use this provider to manage Azure Data Explorer resources.

## Example Usage

```hcl
provider "adx" {
  # adx_endpoint    = "..."
  # client_id       = "..."
  # client_secret   = "..."
  # tenant_id       = "..."
}

resource "adx_table" "test" {
  name          = "Test1"
  database_name = "test-db"

  # either
  table_schema  = "f1:string,f2:string,f3:int"

  # or
  column {
    name = "f1"
    type = "string"
  }
  column {
    name = "f2"
    type = "string"
  }
  column {
    name = "f3"
    type = "int"
  }
}

resource "adx_table_mapping" "test" {
  name          = "TestMapping"
  database_name = "test-db"
  table_name    = adx_table.test.name
  kind          = "Json"
  mapping {
    column   = "f1"
    path     = "$.f1"
    datatype = "string"
  }
  mapping {
    column   = "f2"
    path     = "$.f2"
    datatype = "string"
  }
}

resource "adx_table_retention_policy" "test" {
  database_name      = "test-db"
  table_name         = adx_table.test.name
  soft_delete_period = "500m"
  recoverability     = false
}

resource "adx_function" "test" {
  database_name = "test-db"
  name          = "test_function"
  body          = format("{%s | limit 10}", adx_table.test.name)
}

resource "adx_table_ingestion_batching_policy" "test" {
  database_name         = "test-db"
  table_name            = adx_table.test.name
  max_batching_timespan = "00:10:00"
  max_items      = 501
  max_raw_size_mb       = 129
}

resource "adx_table_row_level_security_policy" "test" {
  database_name = "test-db"
  table_name    = adx_table.test.name
  query         = adx_function.test.name
}

resource "adx_table_caching_policy" "test" {
  database_name      = "test-db"
  table_name         = adx_table.test.name
  data_hot_span      = "30d"
}

resource "adx_table_partitioning_policy" "test" {
  database_name       = "test-db"
  table_name          = adx_table.test.name
  effective_date_time = "2022-07-19T13:56:45Z"

  partition_key {
    column_name = "f1"
    kind        = "Hash"

    hash_properties {
      function                  = "XxHash64"
      max_partition_count       = 64
      seed                      = 2
      partition_assignment_mode = "Uniform"
    }
  }
}

resource "adx_table" "test_update" {
  name          = "test_update"
  database_name = "test-db"

  table_schema = "f1:string,f2:string,f3:int"
}

resource "adx_table_update_policy" "test_update" {
  database_name = "test-db"
  table_name    = adx_table.test_update.name
  query         = adx_table.test.name
  source_table  = adx_table.test.name
  transactional = true
}

```

## Argument Reference

* `adx_endpoint` - (String, Optional) ADX Endpoint URI, starting with `https://`. It can also be sourced from the `ADX_ENDPOINT` environment variable.

* `client_id` - (String, Optional) The client ID. It can also be sourced from the `ADX_CLIENT_ID` environment variable.

* `client_secret` - (String, Optional) The client secret. It can also be sourced from the `ADX_CLIENT_SECRET` environment variable.

* `tenant_id` - (String, Optional) The tenant ID. It can also be sourced from the `ADX_TENANT_ID` environment variable.

* `lazy_init` - (Boolean, Optional) Defer connection to ADX until the first resource is managed. Default is false

* `always_use_provider_credentials` - (Boolean, Optional) By default, a resource uses the provider's `client_id`, `client_secret` and `tenant_id` only where its `cluster` block has none, in configuration or in state. When true, every resource always signs in with the provider's credentials and the ones in its `cluster` block are ignored. Default is false. See [Cluster config per resource](#cluster-config-per-resource).

## Alternative authentication
Above configuration parameters can also be overridden with following environment variables:
```
ADX_ENDPOINT
ADX_CLIENT_ID
ADX_CLIENT_SECRET
ADX_TENANT_ID
```

## Lazy provider initialization
```hcl
provider "adx" {
  adx_endpoint  = "https://adxcluster123.eastus.kusto.windows.net"
  client_id     = "clientId"
  client_secret = "secret"
  tenant_id     = "tenantId"
  lazy_init     = true
}
```

If `lazy_init` is set to true, no connection will be attempted to the ADX cluster until the first resource state load.

## Cluster config per resource

Resources allow overriding any of the cluster attributes specified in the provider config.

The provider config is the "default" config for each resource unless overridden.

*NOTE:* Once a resource overrides an attribute specified in the provider, it will be stored explicitly as state for that resource (instead of computed) and will not be possible to go back to the provider config. For the credentials, use `always_use_provider_credentials` (below) to go back.

```hcl
resource "adx_table" "test" {
  name          = "Test1"
  database_name = "test-db"
  table_schema  = "f1:string,f2:string,f4:string,f3:int"
  cluster {
    uri = "https://adxcluster456.eastus.kusto.windows.net"
  }
}
```

### Using the provider credentials for every resource

A resource that was created with `client_id`, `client_secret` or `tenant_id` in its `cluster` block keeps signing in with the values stored in its state, even after they are removed from the configuration. When the client secret is rotated and the old one is deleted, such resources can no longer be read. This includes resources with `lifecycle { ignore_changes = all }`, whose state is never updated from the configuration.

With `always_use_provider_credentials = true`, every resource signs in with the provider's credentials and takes only `uri` from its `cluster` block:

* credentials in a resource's `cluster` block are ignored and never stored in state;
* credentials already stored in a resource's state are removed from it when the resource is read (the change is saved by the next `apply` or `apply -refresh-only`);
* `uri` is not changed, so no resource is replaced.

```hcl
provider "adx" {
  client_id                       = "clientId"
  client_secret                   = "secret"
  tenant_id                       = "tenantId"
  lazy_init                       = true
  always_use_provider_credentials = true
}

resource "adx_table" "test" {
  name          = "Test1"
  database_name = "test-db"
  table_schema  = "f1:string,f2:string,f4:string,f3:int"
  cluster {
    uri = "https://adxcluster456.eastus.kusto.windows.net"
  }
}
```
