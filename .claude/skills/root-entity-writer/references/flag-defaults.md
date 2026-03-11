# Flag Defaults

Complete list of all `cmd/main.go` flag declarations with their exact default values. All flags use the `flag` standard library package.

**IMPORTANT**: Every flag listed here MUST use the specified default value. Do NOT use zero values for flags that have a non-zero default — zero values can cause runtime issues (e.g., instant timeouts, invalid listen addresses).

## Flag Table

| Flag Name | Type | Default | Description |
|-----------|------|---------|-------------|
| `worker_name` | string | `""` | K8s worker name, used to extract partition number |
| `exclude_sites` | string | `""` | Comma-separated site UIDs to exclude |
| `brokers` | string | `""` | Comma-separated broker addresses. **Flag name is plural** |
| `{entity}_topic` | string | `"ezyvet.database.{entity_lowercase}"` | One per input entity topic |
| `sink_topic` | string | `""` | Output topic name |
| `sink_schema_guid` | string | `""` | Schema GUID for sink records |
| `db_root_dir` | string | `""` | Base data path where DBs are located |
| `db_cache_size_mb` | int | `16` | DB cache size in MB |
| `db_memtable_size_mb` | int | `16` | DB memtable size in MB |
| `db_num_memtables` | int | `2` | Number of memtables |
| `db_compactors` | int | `1` | Number of compactors |
| `backup_dir` | string | `""` | Backup directory path |
| `backup_tiered_dir` | string | `""` | Tiered archive directory path |
| `backup_interval` | duration | `5 * time.Minute` | Interval between backups |
| `backup_max_checkpoints` | int | `24` | Maximum number of checkpoints to keep |
| `backup_tiered_arch_interval` | duration | `1 * time.Hour` | Minimum interval between tiered archive uploads |
| `runner_max_batches` | int | `20` | Maximum batches before backing up and switching consumer |
| `runner_batch_workers` | int | `1` | Number of batch workers |
| `dd_service` | string | `appName` | DataDog service name. **Default is the appName constant, NOT empty string** |
| `dd_agent_host` | string | `""` | DataDog agent host |
| `dd_otlp_grpc_endpoint` | string | `""` | OTel OTLP gRPC endpoint |
| `dd_interval` | duration | `5 * time.Second` | DataDog reporting interval |
| `rate_logger_interval` | duration | `1 * time.Minute` | Rate logging middleware interval |
| `log_level` | int | `0` | Log level (int, NOT string). 0 = INFO |
| `s3_sync_bucket` | string | `""` | S3 bucket for sync |
| `s3_sync_timeout` | duration | `2 * time.Minute` | S3 sync timeout |
| `healthcheck_port` | string | `"8080"` | Healthcheck server port |
| `healthcheck_lag` | duration | `1 * time.Minute` | Max duration since last execution before unhealthy |
