---
page_title: "adx_database_managed_identity_policy_entry Resource - terraform-provider-adx"
subcategory: ""
description: |-
  Manages a single identity's entry in a database-level managed identity policy in ADX.
---

# Resource `adx_database_managed_identity_policy_entry`

Manages one managed identity's entry in the managed identity policy of a single database in ADX (Azure Data Explorer). The policy controls which managed identities may be used for which purposes (`AllowedUsages`) in this database, e.g. `AutomatedFlows` for update policies and continuous exports that run with a managed identity.

Cluster- and database-level policies are additive: an operation is allowed if the usage is allowed at either level. Use this resource to grant a usage only in specific databases, and [`adx_cluster_managed_identity_policy_entry`](adx_cluster_managed_identity_policy_entry.md) to grant it in all databases.

Each resource owns exactly one identity's entry in one database. Entries for other identities, whether managed by other resources or created manually, are left untouched.

See: [ADX - Managed Identity Policy](https://learn.microsoft.com/en-us/kusto/management/managed-identity-policy)

## Example Usage

```terraform
resource "adx_database_managed_identity_policy_entry" "system" {
  database_name  = azurerm_kusto_database.example.name
  object_id      = "system"
  allowed_usages = ["AutomatedFlows"]
}

resource "adx_database_managed_identity_policy_entry" "user_assigned" {
  database_name  = azurerm_kusto_database.example.name
  object_id      = "00000000-0000-0000-0000-000000000000"
  allowed_usages = ["NativeIngestion"]
}
```

## Argument Reference

- **database_name** (String, Required) Database whose managed identity policy holds the entry. Changing this forces a new resource: the entry is removed from the old database and created in the new one. Reference the database resource instead of a literal name, so Terraform destroys this resource before the database.
- **object_id** (String, Required) Object (principal) ID of a managed identity assigned to the cluster, or `system` for the cluster's system-assigned identity. Always use `system` for the system-assigned identity, not its object ID: both refer to the same entry, so two resources would overwrite each other. Changing this forces a new resource.
- **allowed_usages** (Set of String, Required) Usages allowed for this identity, e.g. `All`, `AutomatedFlows`, `AzureAI`, `DataConnection`, `ExportRequest`, `ExternalDataRequest`, `ExternalTable`, `NativeIngestion`, `SqlRequest`. `SandboxArtifacts` is only allowed in the cluster-level policy. `All` must be used alone: ADX stores only `All` when it is combined with other usages, so the provider rejects such a combination at plan time. Other values are passed to ADX as-is and validated there.
- **cluster** (Optional) `cluster` Configuration block (defined below) for the target cluster (overrides any config specified in the provider)

`cluster` Configuration block for connection details about the target ADX cluster

*Note*: Any attributes specified here override the cluster config specified in the provider. Once a resource overrides an attribute specified in the provider, it will be stored explicitly as state for that resource and will not be possible to go back to the provider config unless explicitly unset.

- **uri** - (String, Optional) Target ADX cluster endpoint URI, starting with `https://`
- **client_id** - (String, Optional) The client ID for a service principal having admin access to this cluster/database.
- **client_secret** - (String, Optional) The client secret for a service principal having admin access to this cluster/database
- **tenant_id** - (String, Optional) Id for the tenant to which the service principal belongs

## Attribute Reference

In addition to all arguments above, the following attributes are exported:

- **id** - The ID of this resource.

## Import

```shell
terraform import adx_database_managed_identity_policy_entry.example "<cluster_endpoint>|<database_name>|database_managed_identity|<object_id or system>"
```

## Notes

- Requires `AllDatabasesAdmin` on the cluster.
- The identity must already be assigned to the cluster, otherwise ADX rejects the command.
- If an entry for the identity already exists in this database (e.g. created manually), creating the resource takes it over and overwrites its `allowed_usages`; the plan only shows a create. Import the entry first (see Import) to see the difference in the plan.
- Declare each identity in at most one `adx_database_managed_identity_policy_entry` per database. Two resources with the same `object_id` and `database_name` overwrite each other's `allowed_usages` on every apply, and the provider can't detect this. An entry for the same identity in the cluster-level policy (`adx_cluster_managed_identity_policy_entry`) is separate and doesn't conflict.
- ADX has no command to change a single entry, so the provider reads the database's whole policy, replaces this identity's entry and writes the list back. Changes are serialized only within one provider configuration. Provider aliases or separate runs targeting the same database (or manual edits at the same moment) can overwrite each other's entries without an error; the next plan then shows a create for the lost entry.
- Destroying the last managed entry deletes the database's policy.
- Resources that use the identity, e.g. `adx_table_update_policy` with `managed_identity = "system"`, don't reference this resource. Add `depends_on = [adx_database_managed_identity_policy_entry.system]` to them, otherwise Terraform may create both in parallel and ADX rejects the update policy on the first apply.
- `allowed_usages` is compared case-insensitively: ADX stores canonical casing (e.g. `all` as `All`), the configured spelling is kept in state. Listing the same usage twice in different case is rejected at plan time.
- If an identity is removed from the cluster while the policy still has an entry for it, ADX rejects every change to the policy, including updates and destroys of this resource, with "Please verify the managed identity is assigned to your cluster". Remove the stale entry manually (`.alter database <name> policy managed_identity` without it, or `.delete database <name> policy managed_identity`) and re-apply.
