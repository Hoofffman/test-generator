# Flow API Reference

## Table of Contents
- [Core Types](#core-types)
  - [Runner](#runner)
  - [ConsumerGroup](#consumergroup)
  - [Source](#source)
  - [Consumer Interface](#consumer-interface)
  - [Meta](#meta)
  - [PreProcessMiddleware](#preprocessmiddleware)
  - [Helper Functions](#helper-functions)
- [Store Package](#store-package)
  - [Proto](#proto)
  - [KeyValue](#keyvalue)
  - [InvertedIndex](#invertedindex)
  - [ProtoInvertedIndex](#protoinvertedindex)
- [Sink Package](#sink-package)
  - [Buffered](#buffered)
  - [Producer Interface](#producer-interface)
  - [OutputReducer](#outputreducer)
  - [Schema Registry](#schema-registry)
- [Backup Package](#backup-package)
  - [OffsetSnapshot](#offsetsnapshot)
  - [Config](#config)
  - [Restore](#restore)
  - [Executor](#executor)
  - [Archiver](#archiver)
  - [Backupable Interface](#backupable-interface)
- [DB Package](#db-package)
  - [DB](#db)
  - [Namespace](#namespace)
  - [Option](#option)
- [Partitioner Package](#partitioner-package)
- [Record Package](#record-package)
- [Admin Package](#admin-package)
- [Auth Package](#auth-package)
- [Metrics Package](#metrics-package)
- [HealthCheck Package](#healthcheck-package)
- [EzyVet Package](#ezyvet-package)
- [FlowTest Package](#flowtest-package)
- [Configuration Defaults](#configuration-defaults)

---

## Core Types

### Runner

Orchestrates the main execution loop. Processes consumers sequentially across ConsumerGroups.

```go
type RunnerConfig struct {
    BatchSize    int           // Records per read batch (default: 16,384)
    BatchWorkers int           // Parallel workers for processing batches (default: 1)
    MaxBatches   int           // Batches before backup trigger (default: 20)
    Timeout      time.Duration // Read timeout per batch (default: 1s)
    Exhaust      bool          // Consume all existing on startup (default: true)
}

func DefaultRunnerConfig() RunnerConfig

// NewRunner creates a runner from ConsumerGroups.
// waitForProcessing is typically bufSink.Flush.
// Returns *Runner directly (no error).
func NewRunner(
    groups []*ConsumerGroup,
    waitForProcessing func(context.Context) error,
    cfg RunnerConfig,
    middlewares []PreProcessMiddleware,
) *Runner

func (r *Runner) Run(ctx context.Context) error    // Main loop (exhaust then continuous)
func (r *Runner) LastExecuted() time.Time           // Implements healthcheck.Reporter
func (r *Runner) Close() error                      // Closes all consumer groups
```

### ConsumerGroup

Groups consumers with a shared database for coordinated checkpoint-based backup.

```go
// NewConsumerGroup creates a group with shared database, backup config, archiver, and offset map.
// The offsetMap is returned by backup.Restore and contains per-topic offset snapshots.
func NewConsumerGroup(
    ctx context.Context,
    database backup.Backupable,
    cfg backup.Config,
    archiver backup.Archiver,
    offsetMap map[string]backup.OffsetSnapshot,
    consumers ...Consumer,
) (*ConsumerGroup, error)

func (g *ConsumerGroup) Consumers() []Consumer
func (g *ConsumerGroup) ShouldBackup(ignoreInterval bool) bool
func (g *ConsumerGroup) Backup(tierEligible bool) error
func (g *ConsumerGroup) Close() error    // Closes the shared database
```

### Source

Kafka consumer for a specific topic/partition using a **shared client**. Sources start unassigned and are assigned/revoked by the Runner during execution.

```go
const OffsetEarliest = int64(-2)

// NewSourceClient creates a shared *kgo.Client for all sources.
func NewSourceClient(brokers []string, opts ...kgo.Opt) (*kgo.Client, error)

func DefaultSourceOpts() []kgo.Opt  // FetchMinBytes:256KB, FetchMaxBytes:2MB, FetchMaxWait:100ms, MaxConcurrentFetches:1

// NewSource creates a source using a shared client. No broker/opts params — those are on the client.
func NewSource(
    client *kgo.Client,
    topic string,
    partition int,
    exporter *metrics.DataDogExporter, // nil to skip metrics
) (*Source, error)

func (s *Source) Read(ctx context.Context, maxRecords int) ([]*kgo.Record, error)
func (s *Source) Offset() int64
func (s *Source) AckOffset(record *kgo.Record)
func (s *Source) ResetOffsetTo(ctx context.Context, offset int64) error
func (s *Source) Topic() string
func (s *Source) Partition() int
func (s *Source) Assign()    // Resume consuming from this partition on the shared client
func (s *Source) Revoke()    // Stop consuming from this partition on the shared client
```

### Consumer Interface

Implement this for each entity type. Simpler than before — no `Stores()` or `Close()`.

```go
type Consumer interface {
    Consume(*kgo.Record, Meta) error
    Source() *Source
}
```

### Meta

Metadata context passed through the pipeline. Carries structured logger and record context.

```go
type Meta struct {
    Logger        *slog.Logger         // Auto-configured with topic, partition, offset
    RecordContext context.Context       // kgo.Record.Context for telemetry tracing
    Timestamp     time.Time            // Record timestamp
    Headers       []kgo.RecordHeader   // Record headers
}

func NewMeta(record *kgo.Record, logger ...*slog.Logger) Meta
```

### PreProcessMiddleware

Filter/transform records before consumption. Return `true` to continue processing, `false` to skip.

```go
type PreProcessMiddleware func(record *kgo.Record) (bool, error)
```

### Helper Functions

```go
func NewKafkaProducer(brokers []string, partitioner kgo.Partitioner, opts ...kgo.Opt) (*kgo.Client, error)
func DefaultProducerOpts() []kgo.Opt  // AllISRAcks, 30MB batch, Zstd level 3, 2048 buffered
func ExtractPartitionNumber(workerName string) (int, error)  // "worker-3" → 3
```

---

## Store Package

All stores use a shared `db.DB` instance (returned by `backup.Restore`) and a `db.Namespace` for key isolation.

### Proto

Protobuf key-value store backed by Pebble DB. **Keys are proto.Message, not strings.**

```go
// NewProto creates a Proto store from a shared database and namespace. No error return.
func NewProto(database db.DB, ns db.Namespace) Proto

func (p Proto) Get(key, dest proto.Message) (bool, error)     // key is proto.Message
func (p Proto) Persist(key, value proto.Message) error         // key is proto.Message
```

**Note:** Proto has no `Delete` method. To delete, use `KeyValue.Persist(key, nil)` which calls `db.Delete` internally. For tombstone handling in consumers, track the UID from the persisted record, then overwrite or use the inverted index `InvalidatePrefix` pattern.

### KeyValue

Low-level byte key-value store with namespace isolation.

```go
// NewKeyValue creates a KeyValue store from a shared database and namespace.
func NewKeyValue(database db.DB, ns db.Namespace) KeyValue

func (k KeyValue) Get(key []byte) ([]byte, error)
func (k KeyValue) Persist(key, value []byte) error  // Deletes key when value is nil/empty
```

### InvertedIndex

Tracks parent→child byte relationships. Used to find dependent entities when a reference entity changes.

```go
// NewInvertedIndex creates an index from a shared database and namespace. No error return.
func NewInvertedIndex(database db.DB, ns db.Namespace) InvertedIndex

// Index updates parent→child mapping. Removes old parent, stores new parent.
func (i InvertedIndex) Index(persistedParent, receivedParent, child []byte) error

// Scan iterates all children for a parent, passing decoded child bytes to fn.
func (i InvertedIndex) Scan(parent []byte, fn func(child []byte) error) error

// PrefixScan iterates over raw keys sharing the parent prefix (lower-level than Scan).
func (i InvertedIndex) PrefixScan(parent []byte, fn func([]byte) error) error

// Exists returns true if the given parent has at least one child in the index.
func (i InvertedIndex) Exists(parent []byte) (bool, error)

// Delete removes a specific parent→child relationship.
func (i InvertedIndex) Delete(parent, child []byte) error

// InvalidatePrefix removes ALL children under a parent prefix.
func (i InvertedIndex) InvalidatePrefix(parent []byte) error
```

### ProtoInvertedIndex

Protobuf-typed wrapper around InvertedIndex. Same methods but with `proto.Message` parameters.

```go
// NewProtoInvertedIndex creates from a shared database and namespace. No error return.
func NewProtoInvertedIndex(database db.DB, ns db.Namespace) ProtoInvertedIndex

func (p ProtoInvertedIndex) Index(persistedParent, receivedParent, child proto.Message) error
func (p ProtoInvertedIndex) Scan(parent proto.Message, fn func([]byte) error) error
func (p ProtoInvertedIndex) PrefixScan(parent proto.Message, fn func([]byte) error) error
func (p ProtoInvertedIndex) Exists(parent proto.Message) (bool, error)
func (p ProtoInvertedIndex) Delete(parent, child proto.Message) error
func (p ProtoInvertedIndex) InvalidatePrefix(parent proto.Message) error
```

---

## Sink Package

### Buffered

Async batching producer. Buffers records and flushes in configurable batches.

```go
type BufferedConfig struct {
    BatchSize  int           // Records per produce batch (default: 16,384)
    BufferSize int           // Channel buffer size (default: 100)
    Timeout    time.Duration // Produce timeout (default: 5s)
}

func DefaultBufferedConfig() BufferedConfig

// NewBuffered creates a buffered sink. Error channel MUST be read by caller.
// Filters return true to SKIP the record, false to process it.
func NewBuffered(
    cfg BufferedConfig,
    producer Producer,
    filters ...func(record *kgo.Record) (bool, error),
) (*Buffered, <-chan error)

func (b *Buffered) Run(ctx context.Context)       // Start background goroutine
func (b *Buffered) Sink(msg *kgo.Record) error     // Enqueue record (applies filters)
func (b *Buffered) Flush(ctx context.Context) error // Wait for all records to be processed, then flush producer
func (b *Buffered) LastExecuted() time.Time        // Implements healthcheck.Reporter
func (b *Buffered) Close()
```

### Producer Interface

```go
type Producer interface {
    ProduceSync(ctx context.Context, records ...*kgo.Record) kgo.ProduceResults
    Flush(ctx context.Context) error
    Close()
}
```

### OutputReducer

Deduplication via SHA256 hash comparison. Uses the shared `db.DB` with a namespace.

```go
// NewOutputReducer creates a reducer from a shared database and namespace. No error return.
func NewOutputReducer(database db.DB, ns db.Namespace) OutputReducer

// Published returns true if the record has already been published (SKIP), false if new/changed.
func (o OutputReducer) Published(key, value []byte) (bool, error)

// Invalidate removes the stored hash for a key, ensuring next Published returns false.
func (o OutputReducer) Invalidate(key []byte) error
```

### Schema Registry

```go
// ValueSchemaGUIDHeaders creates record headers for schema registry integration.
func ValueSchemaGUIDHeaders(guid string) ([]kgo.RecordHeader, error)
```

---

## Backup Package

### OffsetSnapshot

Captures Kafka consumer position at a point in time.

```go
type OffsetSnapshot struct {
    Offset    int64  `json:"offset"`
    Topic     string `json:"topic"`
    Partition int    `json:"partition"`
}
```

### Config

Backup-related configuration.

```go
type Config struct {
    Dir                   string        // Local checkpoint directory
    TieredDir             string        // Tiered (S3) storage directory
    MaxCheckpoints        int           // Max local checkpoints to keep (minimum 2)
    TieredArchiveInterval time.Duration // Min interval between tiered uploads
    Interval              time.Duration // Backup interval
}
```

### Restore

Top-level function to restore database from checkpoints.

```go
// Restore finds the latest valid checkpoint (local first, then tiered storage),
// removes any existing DB at dbPath, and restores into a new DB.
// Returns (db.DB{}, nil, nil) if no checkpoints exist (creates new empty DB).
func Restore(dir, tieredDir, dbPath string, opts ...db.Option) (db.DB, map[string]OffsetSnapshot, error)
```

### Executor

Coordinates checkpoint-based backup for a database.

```go
func NewExecutor(db Backupable, cfg Config, archiver archiver) (*Executor, error)

// Backup creates a Pebble checkpoint with offset metadata. Prunes old checkpoints.
// tierEligible controls whether to upload to tiered storage.
func (e *Executor) Backup(offsets map[string]OffsetSnapshot, tierEligible bool) error
```

### Archiver

Background checkpoint archival to tiered storage.

```go
// NewArchiver creates an archiver that uploads checkpoints to dir.
// Error channel MUST be read by caller.
func NewArchiver(dir string) (Archiver, <-chan error)

func (a Archiver) Run(ctx context.Context)                        // Blocks until context cancelled
func (a Archiver) Archive(id int, checkpointDir string) error     // Queue checkpoint for upload
```

### Backupable Interface

Implemented by `db.DB`.

```go
type Backupable interface {
    Backup(destDir string) error
    Close() error
}
```

---

## DB Package

### DB

Low-level database backed by Pebble. All operations are namespace-scoped.

```go
func New(path string, opts ...Option) (DB, error)

// Restore copies a checkpoint into path and opens a new DB.
func Restore(path, checkpoint string, opts ...Option) (DB, error)

func (d DB) Get(ns Namespace, key []byte) ([]byte, error)
func (d DB) Set(ns Namespace, key, value []byte) error
func (d DB) Delete(ns Namespace, key []byte) error
func (d DB) DeletePrefix(ns Namespace, prefix []byte) error
func (d DB) PrefixScan(ns Namespace, prefix []byte, fn func(key []byte) error) error
func (d DB) PrefixExists(ns Namespace, prefix []byte) (bool, error)
func (d DB) Backup(destDir string) error    // Pebble checkpoint
func (d DB) Close() error
```

### Namespace

Compact numeric identifier for key namespacing. Applications define their own namespace constants.

```go
type Namespace uint8
```

Usage in application code:
```go
const (
    Contact  db.Namespace = iota
    Hospital
    Address
    // ... one per entity store and index
    Reducer  // Always last
)
```

### Option

Database configuration options.

```go
type Option func(*pebble.Options)

func WithCache(size int64) Option           // Block cache size in bytes
func WithMemTable(size, count int) Option   // Memtable size in bytes and count
func WithCompactors(goroutines int) Option  // Concurrent compaction goroutines
func WithBloomFilter(bitsPerKey int) Option // Bloom filter on all levels
```

---

## Partitioner Package

Both return error channels that **MUST** be read.

```go
// NewMurmur2 creates a Kafka partitioner using Murmur2 hash.
func NewMurmur2() (kgo.Partitioner, <-chan error)

// NewStatic creates a partitioner that always routes to the specified partition.
func NewStatic(partition int) (kgo.Partitioner, <-chan error)
```

---

## Record Package

Attaches/extracts partitioning keys via record context (used by partitioners).

```go
func SetPartitioningKey(record *kgo.Record, partitioningKey string) *kgo.Record
func PartitioningKey(record *kgo.Record) ([]byte, error)
```

---

## Admin Package

```go
type TopicConfig struct {
    Partitions        int32
    ReplicationFactor int16
    Properties        map[string]string
}

// DefaultTopicConfig returns config with broker defaults.
// Properties: retention.ms=-1, cleanup.policy=compact, compression.type=producer
func DefaultTopicConfig() TopicConfig

// CreateTopic creates a Kafka topic. No error if topic already exists.
// Waits for topic to be visible across all brokers before returning.
func CreateTopic(ctx context.Context, brokers []string, name string, cfg TopicConfig, opts ...kgo.Opt) error
```

---

## Auth Package

```go
// IAMSASLOpts returns kgo.Opt for AWS IAM SASL authentication with TLS 1.2+.
func IAMSASLOpts(ctx context.Context) ([]kgo.Opt, error)
```

---

## Metrics Package

```go
// Source interface implemented by flow.Source
type Source interface {
    Offset() int64
    Topic() string
    Partition() int
}

// SourceMonitor exports Kafka lag metrics (offset, lag, lag_ms) to DataDog.
func NewSourceMonitor(kafkaOpts ...kgo.Opt) (SourceMonitor, error)
func (m SourceMonitor) Export(ctx context.Context, client *statsd.Client, sources []Source, prefix string, sampleRate float64) error
func (m SourceMonitor) Close()

// DataDogExporter sends metrics to DataDog via StatsD.
// Error channel MUST be read by caller.
func NewDataDogExporter(
    host, namespace string,
    tags []string,
    interval time.Duration,
    sourceMonitor SourceMonitor,
) (*DataDogExporter, <-chan error, error)

func (d *DataDogExporter) Run(ctx context.Context)
func (d *DataDogExporter) RegisterSource(source Source) error  // Must call before Run()

// RateLogger is a PreProcessMiddleware that logs message rates per topic.
func NewRateLogger(ctx context.Context, interval time.Duration) *RateLogger
func (r *RateLogger) Middleware(record *kgo.Record) (bool, error)  // Always returns true
```

---

## HealthCheck Package

```go
type Reporter interface {
    LastExecuted() time.Time
}

// NewHandler creates HTTP handler. Healthy (200) if ANY component executed within threshold.
func NewHandler(threshold time.Duration, components ...Reporter) Handler

// Handler implements http.Handler (ServeHTTP)
```

Both `Runner` and `Buffered` implement `Reporter`.

---

## EzyVet Package

EzyVet-specific utilities for CDC record processing.

```go
// KeyFromHeaders extracts site_uid and entity_id from Kafka record headers.
func KeyFromHeaders(headers []kgo.RecordHeader) (*ezyvetpb.Key, error)

// SiteExcluder creates a PreProcessMiddleware that filters out records from specified site UIDs.
func SiteExcluder(excludeSites []string) flow.PreProcessMiddleware
```

---

## FlowTest Package

Test utilities for integration and unit tests. Uses embedded Kafka on `localhost:9092`.

```go
func RunnerConfig() flow.RunnerConfig           // BatchSize:1, BatchWorkers:1, MaxBatches:1, Timeout:50ms, Exhaust:false
func BufferedSinkConfig() sink.BufferedConfig    // BatchSize:1, Timeout:50ms, BufferSize:10
func SourceOptions() []kgo.Opt                   // FetchMinBytes:1, FetchMaxWait:50ms
func ProducerOptions() []kgo.Opt                 // NoAck, NoCompression, MaxBuffered:1
func DBOptions() []db.Option                     // WithCache:2MB, WithMemTable:4MB/2, WithCompactors:1

func InitLogging(t *testing.T)                   // Captures slog output to test log

func CreateTopics(t *testing.T, brokers, topics []string, timeout time.Duration)
func DeleteTopics(t *testing.T, brokers, topics []string, timeout time.Duration)

func Producer(t *testing.T, brokers []string, partition int) *kgo.Client
func Consumer(t *testing.T, brokers []string, topic string, partition int, offset int64) *kgo.Client

// ConsumeRecords polls until expectedCount records or context deadline.
func ConsumeRecords[T any](ctx context.Context, t *testing.T, consumer *kgo.Client, expectedCount int, fromRecord func(*kgo.Record) T) []T

// ConsumeErrors reads error channel in background. Panics on error if errHandler is nil.
func ConsumeErrors(t *testing.T, prefix string, errs <-chan error, errHandler func(error))
```

---

## Configuration Defaults

| Config | Field | Default |
|--------|-------|---------|
| RunnerConfig | BatchSize | 16,384 |
| RunnerConfig | BatchWorkers | 1 |
| RunnerConfig | MaxBatches | 20 |
| RunnerConfig | Timeout | 1s |
| RunnerConfig | Exhaust | true |
| BufferedConfig | BatchSize | 16,384 |
| BufferedConfig | BufferSize | 100 |
| BufferedConfig | Timeout | 5s |
| DefaultSourceOpts | FetchMinBytes | 256 KB |
| DefaultSourceOpts | FetchMaxBytes | 2 MB |
| DefaultSourceOpts | FetchMaxWait | 100ms |
| DefaultSourceOpts | MaxConcurrentFetches | 1 |
| DefaultProducerOpts | RequiredAcks | AllISRAcks |
| DefaultProducerOpts | BatchMaxBytes | 30 MB |
| DefaultProducerOpts | Compression | Zstd level 3 |
| DefaultProducerOpts | MaxBuffered | 2,048 |
| DefaultTopicConfig | Partitions | -1 (broker default) |
| DefaultTopicConfig | ReplicationFactor | -1 (broker default) |
| DefaultTopicConfig | retention.ms | -1 (infinite) |
| DefaultTopicConfig | cleanup.policy | compact |
