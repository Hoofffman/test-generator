# Flow Library Architecture

## Table of Contents
- [Overview](#overview)
- [Module & Dependencies](#module--dependencies)
- [Package Structure](#package-structure)
- [Data Flow](#data-flow)
- [Per-Partition Isolation](#per-partition-isolation)
- [Sequential Consumer Processing](#sequential-consumer-processing)
- [Shared Database Model](#shared-database-model)
- [Backup & Recovery](#backup--recovery)
- [Error Channel Pattern](#error-channel-pattern)

## Overview

Flow is a Kafka-backed stream processing framework implementing **stream-table joins** for real-time data enrichment. It consumes CDC (Change Data Capture) data from Kafka, maintains local entity stores using Pebble DB, and enriches streaming messages with related data before publishing to output topics.

```
Source Topics (CDC)
  ├─ Entity A Topic ──→ Consumer ──→ Store (Pebble DB, shared)
  ├─ Entity B Topic ──→ Consumer ──→ Store + Indexes
  └─ Entity C Topic ──→ Consumer ──→ Store
                                        │
                         Enriched Messages ──→ Buffered Producer ──→ Sink Topics
                                        │
                         Checkpoint Backup ──→ Local + Tiered (S3)
```

## Module & Dependencies

- **Module**: `github.com/idexx-laboratories/flow`
- **Go version**: 1.25.3
- **Key dependencies**:
  - `github.com/twmb/franz-go` - Kafka client (kgo, kadm)
  - `github.com/cockroachdb/pebble/v2` - Local key-value store (replaced Badger)
  - `google.golang.org/protobuf` - Protobuf serialization
  - `github.com/DataDog/datadog-go` - Metrics via StatsD
  - `github.com/aws/aws-sdk-go-v2` - S3 backup, IAM auth

## Package Structure

```
flow/
├── runner.go              # Main execution loop (Runner), Consumer interface, RunnerConfig
├── group.go               # ConsumerGroup: groups consumers with shared DB for coordinated backup
├── source.go              # Source, NewSourceClient, NewSource, DefaultSourceOpts
├── producer.go            # NewKafkaProducer(), DefaultProducerOpts()
├── partition.go           # ExtractPartitionNumber() helper
├── meta.go                # Meta struct (Logger, RecordContext, Timestamp, Headers), NewMeta()
│
├── store/                 # Local storage primitives (all use shared db.DB + db.Namespace)
│   ├── store.go           # Proto (protobuf key-value store)
│   ├── keyvalue.go        # KeyValue store (low-level)
│   ├── index.go           # InvertedIndex, ProtoInvertedIndex
│   └── pb/                # Protobuf definitions (RelationKey)
│
├── sink/                  # Output buffering & publishing
│   ├── buffered_sink.go   # Buffered sink, BufferedConfig, Producer interface
│   ├── output_reducer.go  # OutputReducer deduplication (SHA256 hashes, shared db.DB)
│   └── schema_registry.go # ValueSchemaGUIDHeaders() for schema registry
│
├── backup/                # Disaster recovery (checkpoint-based)
│   ├── executor.go        # Executor, Restore(), OffsetSnapshot, Config, Backupable interface
│   ├── archiver.go        # Archiver (copies checkpoints to tiered storage)
│   └── metadata.go        # Metadata struct for checkpoint tracking
│
├── db/                    # Pebble DB wrapper
│   ├── database.go        # DB type, New(), Restore(), Get/Set/Delete/PrefixScan
│   ├── namespace.go       # Namespace type (uint8 key prefix)
│   └── option.go          # WithCache, WithMemTable, WithCompactors, WithBloomFilter
│
├── partitioner/           # Kafka partitioning strategies
│   ├── hash.go            # NewMurmur2() - Murmur2 hash partitioner
│   └── static.go          # NewStatic() - Direct partition selection
│
├── record/                # Record utilities
│   └── record.go          # SetPartitioningKey(), PartitioningKey() via record context
│
├── metrics/               # Observability
│   ├── exporter.go        # DataDogExporter, Source interface
│   ├── source_monitor.go  # SourceMonitor (Kafka lag: offset, lag, lag_ms)
│   └── middleware.go       # RateLogger middleware (logs msg/s per topic)
│
├── healthcheck/           # Liveness checks
│   └── healthcheck.go     # Reporter interface, Handler (HTTP 200/503)
│
├── admin/                 # Kafka topic management
│   └── topic.go           # TopicConfig, DefaultTopicConfig(), CreateTopic()
│
├── auth/                  # Kafka authentication
│   └── iam_sasl.go        # IAMSASLOpts() - AWS IAM SASL/TLS options
│
├── ezyvet/                # EzyVet-specific utilities
│   ├── key.go             # KeyFromHeaders() - extract site_uid + entity_id
│   ├── middleware.go       # SiteExcluder() - PreProcessMiddleware to filter sites
│   └── pb/                # EzyVet protobuf definitions (Key)
│
├── flowtest/              # Test utilities
│   ├── config.go          # RunnerConfig(), DBOptions(), InitLogging()
│   └── kafka.go           # CreateTopics(), DeleteTopics(), ConsumeRecords(), Producer(), Consumer()
│
└── example/animal/        # Full working example
    ├── cmd/main.go        # Entry point
    ├── runner.go           # Application-specific setup
    ├── animal/             # Animal entity (consumer + producer + indexes)
    ├── species/            # Species entity (consumer)
    └── contact/            # Contact entity (consumer)
```

## Data Flow

### Per Execution Cycle

1. Runner iterates over ConsumerGroups
2. For each group, iterates over consumers **sequentially**
3. For each consumer:
   - Source is assigned (starts consuming from its partition)
   - Batch read records (up to `BatchSize` with `Timeout`)
   - Records are distributed to `BatchWorkers` by key hash for concurrent processing
   - Apply middlewares (filtering, counting) — `true` = continue, `false` = skip record
   - Create `Meta` via `NewMeta(record)` with structured logger
   - Call `consumer.Consume(record, meta)` for each record
   - Ack offset after batch
   - Source is revoked (stops consuming)
   - After `MaxBatches` batches: trigger checkpoint backup
4. Wait for buffered sink to flush before backup (`Flush()`)
5. Create Pebble checkpoint with offset metadata

### Enrichment Pattern (Stream-Table Join)

When a **reference entity** (e.g., Contact) updates:
1. Contact consumer persists the new value to its store
2. Contact consumer uses inverted index to `Scan()` all Animals referencing this Contact
3. For each affected Animal, consumer calls the animal producer's emit function
4. Animal producer assembles the full enriched entity from stores
5. Enriched record is published to the output topic via `Buffered.Sink()`

## Per-Partition Isolation

Each worker instance processes **one Kafka partition**. All stores, indexes, and backups share a single Pebble database with namespace-scoped keys:
- One `db.DB` instance per partition (created via `backup.Restore`)
- Each store/index gets a unique `db.Namespace` (uint8 prefix)
- No shared state between partitions
- No consumer groups — direct partition assignment with manual offset management via shared source client
- `ExtractPartitionNumber(workerName)` extracts partition from worker name (e.g., `"worker-3"` → `3`)

## Sequential Consumer Processing

Consumers run **one at a time**, not in parallel. The Runner processes each consumer's stream in sequence within a group. This simplifies consistency but means health checks account for the total cycle time across all consumers (healthy if ANY component executed recently).

**Consumer ordering matters**: Reference entity consumers (species, contact) should come before the main entity consumer (animal) so that stores are populated before enrichment runs.

## Shared Database Model

All stores, indexes, and the output reducer share a **single Pebble database** instance per partition:

1. `backup.Restore()` creates or restores the shared `db.DB`
2. Each store/index is assigned a `db.Namespace` (uint8) for key isolation
3. `store.NewProto(database, ns)` — no directory paths needed
4. `store.NewProtoInvertedIndex(database, ns)` — same pattern
5. `sink.NewOutputReducer(database, ns)` — same pattern
6. Checkpoint backups capture the entire database atomically

This replaces the old per-store directory model and eliminates per-store backup/restore.

## Backup & Recovery

- **Checkpoint-based**: Uses Pebble's native checkpoint feature (hard-linked SSTs)
- **Sequential IDs**: Checkpoints named 0/, 1/, 2/, ... with metadata.json
- **Tiered archival**: Archiver copies checkpoints to S3-mounted tiered storage
- **Restore priority**: Local checkpoints first, then tiered storage
- **Atomic**: Single database checkpoint captures all stores/indexes/reducer
- **Offset tracking**: Each checkpoint records per-topic offset snapshots
- **Auto-pruning**: Old checkpoints pruned based on `MaxCheckpoints` config
- **Incomplete cleanup**: Checkpoints without metadata.json are removed on startup

## Error Channel Pattern

Many constructors return `<-chan error` that **MUST** be read by the caller:
- `sink.NewBuffered()` → `(*Buffered, <-chan error)`
- `backup.NewArchiver()` → `(Archiver, <-chan error)`
- `metrics.NewDataDogExporter()` → `(*DataDogExporter, <-chan error, error)`
- `partitioner.NewMurmur2()` → `(kgo.Partitioner, <-chan error)`
- `partitioner.NewStatic()` → `(kgo.Partitioner, <-chan error)`

Failure to read these channels will cause the component to block. Use `flowtest.ConsumeErrors()` in tests.
