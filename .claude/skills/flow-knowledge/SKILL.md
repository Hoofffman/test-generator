---
name: flow-knowledge
description: Knowledge base for the idexx-laboratories/flow Go library - a Kafka-backed stream processing framework for stream-table joins and real-time data enrichment. Use when querying information about the flow library, understanding flow's architecture, looking up flow API types/interfaces/functions, understanding how to implement consumers/producers/stores/indexes in flow, debugging flow-based applications, or writing code that uses the flow library. Triggers on mentions of "flow library", "flow framework", "stream joiner", "flow.Runner", "flow.Source", "flow.Consumer", "store.Proto", "InvertedIndex", "BufferedSink", or any question about how flow works.
---

# Flow Knowledge Base

Knowledge base for the `github.com/idexx-laboratories/flow` Go library. All information needed is contained within this skill and its reference files — do NOT attempt to read the flow library source code locally or fetch it from GitHub.

## Quick Summary

Flow is a Kafka-backed stream processing framework that implements **stream-table joins**. It:
- Consumes CDC data from multiple Kafka topics
- Maintains local entity stores (Pebble DB) with protobuf serialization
- Tracks entity relationships via inverted indexes
- Enriches and publishes assembled entities to output topics
- Supports checkpoint-based backup/restore with tiered archival for disaster recovery

Key characteristics: per-partition isolation, sequential consumer processing, shared source client (no consumer groups), ConsumerGroup-based backup coordination, async buffered output.

## Reference Files

Load these based on the query:

- **Architecture & structure**: Read [references/architecture.md](references/architecture.md) for package structure, data flow, backup/recovery design, and overall system architecture.
- **API reference**: Read [references/api-reference.md](references/api-reference.md) for types, interfaces, function signatures, configuration structs, and extension points.
- **Usage examples**: Read [references/usage-patterns.md](references/usage-patterns.md) for inverted index usage examples and testing utilities (flowtest).

## Key Concepts (Quick Reference)

| Concept | Description |
|---------|-------------|
| **Runner** | Orchestrates sequential consumer execution across ConsumerGroups |
| **ConsumerGroup** | Groups consumers with a shared database for coordinated checkpoint backup |
| **Source** | Kafka consumer for one topic/partition using a shared `*kgo.Client` |
| **NewSourceClient** | Creates a shared `*kgo.Client` for all sources |
| **Consumer** | Interface: `Consume()`, `Source()` |
| **Meta** | Per-record context: Logger, RecordContext, Timestamp, Headers |
| **store.Proto** | Protobuf key-value store using shared `db.DB` + `db.Namespace` |
| **InvertedIndex** | Parent→child relationship tracker for stream-table joins |
| **Buffered Sink** | Async batching producer with filter-based deduplication |
| **OffsetSnapshot** | Kafka position snapshot: Offset, Topic, Partition |
| **Archiver** | Background checkpoint archival to tiered storage |
| **OutputReducer** | SHA256-based deduplication via `.Published()` method, uses shared `db.DB` |
| **backup.Restore** | Restores database from checkpoints, returns `(db.DB, offsetMap, error)` |
| **backup.Config** | Backup configuration: Dir, TieredDir, MaxCheckpoints, TieredArchiveInterval, Interval |
| **record** | `SetPartitioningKey()`/`PartitioningKey()` via record context |
| **partitioner** | `NewMurmur2()`, `NewStatic()` — both return error channels |
| **ezyvet** | `KeyFromHeaders()`, `SiteExcluder()` middleware |
| **flowtest** | Test utilities: `CreateTopics()`, `ConsumeRecords()`, `ConsumeErrors()` |
| **admin** | `CreateTopic()`, `DefaultTopicConfig()` |
| **auth** | `IAMSASLOpts()` for AWS IAM SASL authentication |

## Important: Self-Contained Knowledge

This skill contains all the information needed to work with the flow library. Do NOT:
- Read or browse the flow library source code from any local path
- Fetch the flow library source from GitHub (it is a private repository)
- Assume the user has the flow library cloned locally

If a question cannot be answered from the reference files above, inform the user that the information is not available in the current knowledge base and ask them to provide it.
