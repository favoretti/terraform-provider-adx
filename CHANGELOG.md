## v0.0.46

* Fix: `adx_merge_policy` with `entity_type = "database"` failed on every read. The check whether the database exists sent `.show database <name>`, which ADX rejects as a syntax error even for existing databases. It now filters `.show databases` case-insensitively. Reading and deleting a policy also failed for any entity whose name contains a dash (e.g. a database named `test-db`): the name was only escaped on create. (#92)
* Fix: `adx_materialized_view` updates failed with a BadRequest when the source table has an active row level security policy. `allow_mv_without_rls` was only sent on create, but ADX requires it on `.alter` too. (#93)
* Fix: `adx_materialized_view` never reset `auto_update_schema` to `false` or cleared a removed `folder` or `docstring`, which left a permanent diff. `.alter` keeps properties it isn't given, and the provider omitted false and empty values. A changed value is now always sent. (#93)
* `adx_materialized_view` no longer shows a diff for `async`, `backfill`, `update_extents_creation_time`, `max_source_records_for_single_ingest` or `concurrency` once the view exists. They only control how the view is created and its initial backfill, so a change had no effect but still produced a pointless update, and an imported view showed a diff because these values cannot be read back. (#93)

## v0.0.45

* Feat: new optional provider argument `always_use_provider_credentials` (default `false`). When `true`, every resource signs in with the provider's `client_id`, `client_secret` and `tenant_id` and takes only `uri` from its `cluster` block; credentials already stored in state are dropped on the next refresh, and credentials in a `cluster` block are ignored. This unblocks client secret rotation for resources that stored credentials in their `cluster` block, including those with `lifecycle { ignore_changes = all }`. (#90)
* Fix: the debug log no longer prints the provider's `client_secret` when it is defaulted into a resource's `cluster` block. (#90)

## v0.0.44

* New resource: `adx_cluster_managed_identity_policy_entry`, manages one identity's entry in the cluster-level managed identity policy (`AllowedUsages`, e.g. `AutomatedFlows` for update policies) without touching other entries.
* New resource: `adx_database_managed_identity_policy_entry`, the same for a single database's managed identity policy.

## v0.0.43

* Fix: `adx_external_table` updates failing since v0.0.41 whenever `partitions`, `path_format`, or `folder` were set. The `DiffSuppressFunc`s added in v0.0.41 to eliminate the permanent diff also cause the SDK to drop those attributes from the diff entirely once state holds ADX's canonicalized form (e.g. JSON partitions) that's equivalent to the KQL config. `d.Get` then returned that stale, canonicalized state value during apply instead of the configured KQL, producing an invalid `.create-or-alter` statement. The resource now reads these three fields from the raw configuration (`d.GetRawConfig()`) instead, so the KQL the user wrote is always what's sent to ADX.
* Fix: `adx_table_restricted_view_access_policy` panicked on every Create/Update/Read (`enabled: '' expected type 'string', got unconvertible type 'bool'`) — `Read` set the string-typed `enabled` attribute from a `*bool`.
* Breaking: removed the `follower_database` option from `adx_table_restricted_view_access_policy`. It never worked: ADX only supports overriding caching policy and authorized principals on a follower database, there is no `.alter follower database ... policy restricted_view_access` command, and setting it produced a KQL syntax error.
* Fix: `adx_external_table`'s `doc_string` was inserted into the `with(...)` clause unquoted, so any value containing a space (the entire point of a free-text documentation string) produced invalid KQL and failed. Now quoted, matching how `adx_table`'s `docstring` is already handled.

## v0.0.42

* Fix: allow `soft_delete_period = "0s"` on `adx_table_retention_policy` and `adx_materialized_view_retention_policy`. The validation regex rejected a leading zero, but ADX explicitly supports a soft-delete period of 0 in table-level retention policies — the common staging table pattern where a transactional update policy moves the data to a target table and nothing is committed to the source table.
* Feat: `adx_table_retention_policy` and `adx_materialized_view_retention_policy` now fail at plan time when `soft_delete_period` is 0 and `recoverability` is `true`, which ADX does not allow.

## v0.0.41

* Fix: eliminate permanent in-place diff on `adx_external_table` for `folder`, `partitions`, `path_format` and `storage_connection_string`. ADX returns these values in a canonicalized form (unquoted folder, JSON partitions, double-quoted/whitespace-stripped path format, redacted connection string) that differed from the KQL config syntax. Added `DiffSuppressFunc`s that compare the values semantically, and stopped overwriting the sensitive connection string on read.

## v0.0.40

* New resource: `adx_workload_group` (#82)
* New resource: `adx_cluster_request_classification_policy` (#82)

## v0.0.39

* Fix: resolve database name for Fabric KQL databases (#79)

## v0.0.38

* Fix: guard against empty update-policy slice in `adx_table_update_policy` Read to prevent index panic (#78)
* Feat: make test database names configurable via `ADX_TEST_DATABASE` and `ADX_TEST_SHAREABLE_DATABASE` environment variables (#77)

## v0.0.37

* New resource: `adx_merge_policy` (#76)

## v0.0.36

* New resource: `adx_table_security_role` (#75)
* Fix: allow soft delete period value up to 36500 days in retention policy (#73)

## v0.0.35

New resource: `adx_table_restricted_view_policy`

## v0.0.34

* Fixed typo in ingstion_time_policy resource, preventing destroy from working (#69)

## v0.0.33

* Added ability to create an Update Policies with a System- or User-Assigned Managed Identity (#66)

## v0.0.32

* Fixed #45. Add `skip_validation` parameter to `adx_function` resource

## v0.0.31

* Bugfix: add `adx_table_ingestion_time_policy` to provider init

## v0.0.30

* Add new resources: continuous export and external table

## v0.0.29

* Bugfix for `adx_column_encoding_policy`

## v0.0.28

* Bugfix for `adx_column_encoding_policy`

## v0.0.27

* Bugfix for `adx_column_encoding_policy`

## v0.0.26

* Add feature: delete for column encoding policy

## v0.0.24

* Add feature: column encoding policy

## v0.0.23

* update autoUpdateSchema property for given MVs
* Issue #50 - Missing option - ingestiontime
* New resource: `adx_table_ingestion_time_policy`

## v0.0.22

* `adx_function` supports imports now (#48)

## v0.0.21

* Add concurrency and maxSourceRecordsForSingleIngest as optional params to MVs (#42)
* add concurrency and maxSourceRecordsForSingleIngest as optional parameter to mv
* add new predicate and augmented tests

## v0.0.20

* Fixed issue #35. Async materialized view creation now properly polls ADX operations to wait for completion
* Documentation fix for `adx_table_update_policy` attribute `source_table`
* Fixed adding columns to a table using `column` method (previously it only worked using `table_schema` method)
* Fixed Issue #33 "adx_table: Column always wants to be updated" by using DiffSuppression

## v0.0.19

* Fixed issue #30. Float parsing issues for default and empty values from ADX for streamingingestion policy
* Fixed #32. Add `apacheavro` to table_mapping valid types

## v0.0.18

* Added folder and docstring parameters to functions, materialized views, and tables
* Adding streamingingestion policy resource for tables

## v0.0.17

* Bug fixes for tables and views "with" attributes when resource is updated (some are incompatible with .alter)
* Bug fix for cache policies on follower databases (API is eventually consistent, had to add polling for state read)
* Added TF import functionality to all resources
* Acceptance tests for resource updates

## v0.0.16

* Due to a glitch in time-space continuum, this is identical to v0.0.15

## v0.0.15

### Caching polices for tables and views in follower databases

* Added acceptance tests for caching policies on materialized views
* `follower_database` flag for both table and mv caching policies

### Materialized View Improvements

* Acceptance tests for materialized views
* Materialized view bug fixes (found by new acceptance tests)
* allow_mv_without_rls flag for both rls & mv policy creation to help with common issues creating views on top of tables configured with RLS

## v0.0.14

* added csv, orc, parquet mapping types
* fixed cache concurrecy issue, fixed bug in hasStatementResults

## v0.0.13

* Added retention, caching, and RLS policies for materialized views

`adx_materialized_view_caching_policy`
`adx_materialized_view_retention_policy`
`adx_materialized_view_row_level_security_policy`

* Input validation bug fixes for mapping and function resources
* Fixed cluster uri param name in docs
* Fixed possible duplication of function resources

## v0.0.12

* Resource IDs of `adx_table` and `adx_table_mapping` were changed to match the structure of the newly added resources. Should have no impact on normal operation.
* Lazy Init of provider to resolve Issue Unable to create adx and then use the provider at the same time #2
* Cluster config per resource (to manage resources across multiple clusters)
* Refactoring of client & query helpers
* Checks for deleted resources in ADX (previously this caused errors and this provider would not recognize to re-create them)
* Client caching for optimizing control of many resources across many clusters (client per cluster)

## v0.0.11

* New resource: `adx_table_caching_policy`
* New resource: `adx_table_partitioning_policy`
* New resource: `adx_materialized_view`

## v0.0.10

### Table resource improvements:

* Ability to update table definitions (.alter & .alter-merge),
* Table creation from query (.set, .set-or-replace etc..)

### New resources:

* User defined functions
* Table row level security policy
* Table batch ingestion policy
* Table Retention policy
* Table update policy
* Added helper methods for improving ID generation & maintaining policy objects (to make adding more policy types easier)

Table and table mapping resources were not updated to use the new id generation since it requires state migration

Upgraded to go 1.18 and terraform sdk v2.8.0

## v0.0.9

* Fix crash mentioned in #3

## v0.0.8

* Fix validation bugs for `adx_table`

## v0.0.7

* Do not recreate resources as updating them seems to be supported and work well

## v0.0.6

* Make `table_schema` and `column` definition formats in `adx_table` interchangeable

## v0.0.5

* Add support for HCL-style table definitions

## v0.0.4

* Fix some typos (trigger-happy on releases FTW)

## v0.0.3

* Add initial documentation

## v0.0.2

* Add GitHub Actions and TF Registry release

## v0.0.1

* Initial working version
