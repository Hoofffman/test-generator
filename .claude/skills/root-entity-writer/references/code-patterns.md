# Code Patterns

Skeleton patterns for project structure. Flow library implementation details are filled in Pass 2 via `/flow-knowledge`.

## Table of Contents

1. [Consumer Pattern](#consumer-pattern)
2. [Assembler Pattern](#assembler-pattern)
3. [Producer Pattern](#producer-pattern)
4. [Runner Pattern](#runner-pattern)
5. [Config Pattern](#config-pattern)
6. [Main Pattern](#main-pattern)
7. [Namespace Pattern](#namespace-pattern)
8. [Proto Patterns](#proto-patterns)
9. [Go Module Pattern](#go-module-pattern)
10. [s3-sync Library](#s3-sync-library)

---

## Consumer Pattern

File: `internal/{root-entity}/consumer.go`

```go
// Producer interface — defined in consumer package, implemented by producer package
type Producer interface {
    Produce(key *ezyvetpb.Key, meta flow.Meta) error
    Tombstone(key string, meta flow.Meta) error
}

type Consumer struct {
    src      *flow.Source
    store    store.Proto
    // TODO(sub-entity): inverted index fields will be added by sub-entity skills
    producer Producer
}

func NewConsumer(src *flow.Source, store store.Proto, producer Producer) *Consumer
// TODO(sub-entity): index parameters will be added to NewConsumer by sub-entity skills

// Consume implements flow.Consumer.
// TODO(flow): implement in Pass 2. Steps:
// 1. Parse key+value via toKeyAndValue
// 2. Filter (reject invalid records)
// 3. Get persisted record from store
// 4. Update inverted indexes via indexRelations
// 5. store.Persist(key, val) — ALWAYS, even on tombstone (val=nil clears the record)
// 6. If val == nil → return producer.Tombstone(persisted.Uid, meta)
// 7. return producer.Produce(key, meta)
func (c *Consumer) Consume(record *kgo.Record, meta flow.Meta) error

func (c *Consumer) Source() *flow.Source { return c.src }
```

### Helper Functions

```go
// toKeyAndValue — extract key from record headers, unmarshal value from record
// Key: ezyvet.KeyFromHeaders(record.Headers) — use record.Headers, NOT meta.Headers
// Value: nil if record.Value is empty or "null" (tombstone), else protojson.Unmarshal
// Use protojson.UnmarshalOptions{DiscardUnknown: true}
// NOTE: Only takes *kgo.Record — meta is not needed here.
func toKeyAndValue(record *kgo.Record) (*ezyvetpb.Key, *storepb.{Entity}, error)

// filter — reject records with missing required fields (e.g., empty UID)
func (c *Consumer) filter(key *ezyvetpb.Key, val *storepb.{Entity}, meta flow.Meta) bool

// indexRelations — update inverted indexes using the extensible indexEntry pattern.
// Uses a local struct + slice so sub-entity skills can append entries later.
func (c *Consumer) indexRelations(key *ezyvetpb.Key, persisted, received *storepb.{Entity}) error {
    type indexEntry struct {
        index store.ProtoInvertedIndex
        fk    func(*ezyvetpb.Key, *storepb.{Entity}) *ezyvetpb.Key
    }
    var entries []indexEntry // empty for root entity only; sub-entity skills append entries here

    for _, e := range entries {
        if err := e.index.Index(e.fk(key, persisted), e.fk(key, received), key); err != nil {
            return err
        }
    }
    return nil
}

// emit — propagate changes through an inverted index
// On tombstone: invalidate index prefix. On update: scan index + producer.Produce.
func (c *Consumer) emit(index store.ProtoInvertedIndex, key *ezyvetpb.Key, tombstone bool, meta flow.Meta) error
```

### FK Helper Functions (keys.go)

**SCOPE: Empty for root entity.** This file is created as a package placeholder. FK helper functions are added by sub-entity skills when they wire up inverted indexes.

```go
package {rootentity}

// FK helper functions will be added by sub-entity skills.
// Each sub-entity skill adds one function per FK relationship it indexes.
//
// Example pattern (added by sub-entity skills):
//   func hospitalFK(key *ezyvetpb.Key, entity *storepb.{RootEntity}) *ezyvetpb.Key {
//       if entity == nil || entity.HospitalId == 0 { return nil }
//       return &ezyvetpb.Key{SiteUid: key.SiteUid, Id: entity.HospitalId}
//   }
```

---

## Assembler Pattern

File: `internal/{root-entity}/assembler.go`

**SCOPE: Root entity fields only.** The assembler struct holds ONLY the root entity store. Sub-entity stores, indexes, and sub-assembler methods are NOT created by this skill — they are added later by sub-entity skills.

```go
type Assembler struct {
    store store.Proto  // Root entity store ONLY
    // TODO(sub-entity): sub-entity stores and indexes will be added by sub-entity skills
}

func NewAssembler(store store.Proto) Assembler

// Assemble builds output proto. Returns (output, ready, error).
// ready=false means skip emission (dependency missing).
func (a Assembler) Assemble(key *ezyvetpb.Key, meta flow.Meta) (*outpb.{Output}, bool, error)
```

### Assembly Flow (Root Entity Only)

1. Get root entity from store. If not found → return nil, false, nil
2. Build output via a private `assemble{RootEntity}` method that maps root entity fields to output
3. Run sub-assembler loop (empty for root entity — scaffolding for extensibility)
4. Set `modified_at` using `max(latestUpdatedAt, rootEntity.UpdatedAt)` for cross-entity timestamp tracking
5. Return assembled output

**Do NOT create sub-assembler methods.** But DO create the extensible assembler loop scaffolding with an empty `assemblers` slice. This allows sub-entity skills to simply append entries later:

```go
func (a Assembler) Assemble(key *ezyvetpb.Key, meta flow.Meta) (*outpb.{Output}, bool, error) {
    type assembler struct {
        name string
        fn   func(*outpb.{Output}, *ezyvetpb.Key, *storepb.{RootEntity}, flow.Meta) (bool, int64, error)
    }
    var assemblers []assembler // empty for root entity only; sub-entity skills append entries here

    var rootEntity storepb.{RootEntity}
    found, err := a.store.Get(key, &rootEntity)
    if err != nil || !found {
        return nil, false, err
    }

    out, err := a.assemble{RootEntity}(key, &rootEntity)
    if err != nil || out == nil {
        return nil, false, err
    }

    var latestUpdatedAt int64
    for _, a := range assemblers {
        ok, updatedAt, err := a.fn(out, key, &rootEntity, meta)
        if err != nil {
            return nil, false, err
        }
        if !ok {
            meta.Logger.Debug("skipping emission", "assembler", a.name, "key", key)
            return nil, false, nil
        }
        latestUpdatedAt = max(latestUpdatedAt, updatedAt)
    }

    out.ModifiedAt = timestamppb.New(time.Unix(max(latestUpdatedAt, rootEntity.UpdatedAt), 0))

    return out, true, nil
}
```

### Field Conversion Rules

**Active → Status enum**: Use a strict converter that returns an error for invalid values:

```go
// In pb/out/{status_enum}.go:
func NumericActiveToStatus(active uint32) (Status, error) {
    switch active {
    case 0: return Status_INACTIVE, nil
    case 1: return Status_ACTIVE, nil
    default: return 0, fmt.Errorf("invalid active value: %d (must be 0 or 1)", active)
    }
}
```

When the converter returns an error, the assembler should return `(nil, false, err)` — this aborts emission for records with bad data.

**Timestamps** (`google.protobuf.Timestamp`): Always convert, even for zero values — do NOT return nil for epoch 0:

```go
timestamppb.New(time.Unix(entity.CreatedAt, 0))  // epoch 0 → 1970-01-01T00:00:00Z
```

**Dates** (`google.type.Date`): Return nil for values ≤ 0 (not just == 0):

```go
func formatDateOfBirth(timestamp int64) *date.Date {
    if timestamp <= 0 { return nil }
    t := time.Unix(timestamp, 0).UTC()
    return &date.Date{Year: int32(t.Year()), Month: int32(t.Month()), Day: int32(t.Day())}
}
```

---

## Producer Pattern

File: `internal/{root-entity}/producer.go`

```go
type Producer struct {
    topic          string
    sinkSchemaGUID string
    kafka          *sink.Buffered
    reducer        sink.OutputReducer
    assembler      Assembler
}

func NewProducer(assembler Assembler, kafka *sink.Buffered, topic string, reducer sink.OutputReducer, sinkSchemaGUID string) Producer

// Produce assembles and publishes. Key = root entity UID string.
// TODO(flow): implement in Pass 2 (assembler.Assemble → publish)
func (p Producer) Produce(key *ezyvetpb.Key, meta flow.Meta) error

// Tombstone invalidates reducer and sends nil-value record.
// TODO(flow): implement in Pass 2:
//   b := []byte(key)
//   p.reducer.Invalidate(b)
//   headers := sink.ValueSchemaGUIDHeaders(p.sinkSchemaGUID)
//   p.kafka.Sink(&kgo.Record{Key: b, Value: nil, Topic: p.topic, Headers: headers})
func (p Producer) Tombstone(key string, meta flow.Meta) error

// publish marshals proto, checks reducer dedup, sends to sink.
// TODO(flow): implement in Pass 2:
//   proto.Marshal(value) → valBytes
//   p.reducer.Published([]byte(key), valBytes) → if already published, return nil
//   headers := sink.ValueSchemaGUIDHeaders(p.sinkSchemaGUID)
//   p.kafka.Sink(&kgo.Record{Key: []byte(key), Value: valBytes, Topic: p.topic, Headers: headers})
// IMPORTANT: Do NOT use record.SetPartitioningKey(). Create plain kgo.Record with Key/Value/Topic/Headers.
func (p Producer) publish(key string, value *outpb.{Output}) error
```

---

## Runner Pattern

File: `internal/runner.go`

**SCOPE: Root entity components only.** Create only the root entity store, reducer, and root entity consumer. All inverted indexes, sub-entity stores, sources, and consumers are TODO placeholders added by sub-entity skills later.

```go
func NewRunner(ctx context.Context, cfg config.App, archiver backup.Archiver, dd *metrics.DataDogExporter, bufSink *sink.Buffered, sourceClient *kgo.Client, middlewares ...flow.PreProcessMiddleware) (*flow.Runner, error) {
    // TODO(flow): implement in Pass 2. Wiring steps:
    // 1. backup.Restore → shared db.DB + offset map
    // 2. // TODO(sub-entity): inverted indexes will be added by sub-entity skills
    // 3. Create root entity source + root entity store (shared database + namespace)
    //    // TODO(sub-entity): sub-entity sources and stores will be added by sub-entity skills
    // 4. Create reducer (shared database + namespace)
    // 5. go bufSink.Run(ctx)
    // 6. Wire assembler(rootStore) → producer → consumer (root entity only)
    // 7. flow.NewConsumerGroup(ctx, database, cfg.BackupCfg, archiver, offsetMap, rootConsumer)
    //    // TODO(sub-entity): sub-entity consumers will be added to consumer group by sub-entity skills
    // 8. return flow.NewRunner([]*flow.ConsumerGroup{group}, bufSink.Flush, cfg.RunnerCfg, middlewares), nil
}
```

**Key parameters:**
- `archiver backup.Archiver` — NOT compactor
- `sourceClient *kgo.Client` — shared client from `flow.NewSourceClient()` in main
- `bufSink *sink.Buffered` — created in main

**Consumer group contains only the root entity consumer.** Sub-entity consumers are added later by sub-entity skills. Final consumer ordering (lookup first → root last) is achieved after all sub-entity skills have run.

---

## Config Pattern

File: `config/config.go`

```go
import (
    "github.com/idexx-laboratories/flow"
    "github.com/idexx-laboratories/flow/backup"
    "github.com/idexx-laboratories/flow/db"
    "github.com/idexx-laboratories/flow/sink"
    "github.com/twmb/franz-go/pkg/kgo"
)

type Topics struct {
    {Entity1} string  // One field per input topic
    {Entity2} string
    Sink      string  // Always present: output topic
}

type App struct {
    Brokers         []string
    Partition       int
    Topics          Topics
    SinkSchemaGUID  string
    SourceOptions   []kgo.Opt
    ProducerOptions []kgo.Opt
    DBRootDir       string
    DBOptions       []db.Option
    BackupCfg       backup.Config  // NOT flat BackupDir/BackupInterval
    ExcludedSites   []string
    RunnerCfg       flow.RunnerConfig
    BufferedSinkCfg sink.BufferedConfig
}
```

---

## Main Pattern

File: `cmd/main.go`

### Structure

1. **Constants**: `appName`, `ddNamespace = "flow"`
2. **Flags** (use `flag` package) — see [references/flag-defaults.md](references/flag-defaults.md) for the complete list with exact default values. **Every flag MUST use the default specified in that file.** Do NOT use zero values for flags that have non-zero defaults.
3. **main()**: Parse flags → `flow.ExtractPartitionNumber(*workerName)` → await S3 mount → build config → `run(ctx, cfg)`
4. **run()**: TODO(flow) — create flow components and wire runner (filled in Pass 2)
5. **Helpers**: `createOutputTopic`, `setupDataDog`, `setupOTel`, `startHealthcheckServer`, `consumeErrorsFor`, `setupLogger`, `awaitMount`

### main() Pattern

```go
func main() {
    flag.Parse()
    ctx := context.Background()
    setupLogger(*logLevel)

    partition, err := flow.ExtractPartitionNumber(*workerName)
    if err != nil {
        log.Fatalf("Unable to get target partition number: %v", err)
    }

    mountCtx, cancel := context.WithTimeout(ctx, *s3SyncTimeout)
    awaitMount(mountCtx, *s3SyncBucket, *backupTieredDir, 5*time.Second)
    cancel()

    dbOptions := []db.Option{
        db.WithCache(int64(*dbCacheSizeMB) << 20),
        db.WithMemTable(*dbMemTableSizeMB<<20, *dbNumMemtables),
        db.WithCompactors(*dbCompactors),
    }

    // RunnerCfg: MUST use flow.DefaultRunnerConfig() with overrides, NOT a zero-value literal.
    // DefaultRunnerConfig() contains important defaults that zero values would miss.
    runnerCfg := flow.DefaultRunnerConfig()
    runnerCfg.MaxBatches = *runnerMaxBatches
    runnerCfg.BatchWorkers = *runnerBatchWorkers

    // TieredDir: MUST append partition number for multi-partition isolation.
    // Without this, multiple partitions on the same node collide on the same backup directory.
    tieredDir := filepath.Join(*backupTieredDir, strconv.Itoa(partition))

    // BufferedSinkCfg: MUST use sink.DefaultBufferedConfig(), NOT a zero-value literal.
    // Build config with all flags, then call run(ctx, cfg)
    // cfg := config.App{
    //     ...
    //     RunnerCfg:       runnerCfg,
    //     BufferedSinkCfg: sink.DefaultBufferedConfig(),
    //     BackupCfg: backup.Config{..., TieredDir: tieredDir, ...},
    //     ...
    // }
}
```

**Partition extraction**: Use `flow.ExtractPartitionNumber(*workerName)`, NOT a direct partition flag. The partition is derived from the K8s pod name.

**Log level**: `log_level` is `int` (not string). `setupLogger` takes an int level value (e.g., `0` for INFO).

**DB options**: Always configure all four: `db.WithCache`, `db.WithMemTable` (size + count), `db.WithCompactors`.

### run() Skeleton

```go
func run(ctx context.Context, cfg config.App) {
    // MUST create a cancellable context and defer cleanup for all closeable resources
    ctx, cancel := context.WithCancel(ctx)
    defer cancel()

    // TODO(flow): implement in Pass 2. Component creation order:
    // 1. createOutputTopic (with 10-second timeout context)
    // 2. setupDataDog → dd
    // 3. setupOTel → kotelOpts (append to source/producer options)
    // 4. partitioner.NewStatic(cfg.Partition) → part (consume error channel)
    // 5. flow.NewSourceClient(brokers, sourceOpts...) → sourceClient; defer sourceClient.Close()
    // 6. flow.NewKafkaProducer(brokers, part, producerOpts...) → kafkaProducer; defer producer.Close()
    // 7. sink.NewBuffered(cfg, kafkaProducer) → bufSink (consume error channel)
    // 8. backup.NewArchiver(tieredDir) → archiver (consume error channel, run in goroutine)
    // 9. Middleware: metrics.NewRateLogger + ezyvet.SiteExcluder
    // 10. internal.NewRunner(ctx, cfg, archiver, dd, bufSink, sourceClient, middlewares...)
    // 11. dd.Run in goroutine (if dd != nil)
    // 12. runner.Run in goroutine, healthcheck blocks main
}
```

**IMPORTANT resource cleanup**: `run()` MUST:
- Create cancellable context: `ctx, cancel := context.WithCancel(ctx)` + `defer cancel()`
- Defer close on source client: `defer sourceClient.Close()`
- Defer close on producer: `defer producer.Close()`
- Use 10-second timeout for `createOutputTopic`

**IMPORTANT**: Use `partitioner.NewStatic(cfg.Partition)`, NOT `partitioner.NewMurmur2()`. Each worker handles exactly one partition.

**Auth**: `auth.IAMSASLOpts` is called in `main()` before building config, appended to `SourceOptions` and `ProducerOptions` via `flow.DefaultSourceOpts()`/`flow.DefaultProducerOpts()`.

### Helper Implementations

```go
// consumeErrorsFor — MUST use panic(), NOT log.Fatalf().
// panic is recoverable by goroutine recovery; log.Fatalf kills the process immediately.
func consumeErrorsFor(component string, errs <-chan error) {
    for err := range errs {
        slog.With("component", component).Error("error", "error", err)
        panic(fmt.Sprintf("%s error: %v", component, err))
    }
}

func setupLogger()  // slog JSON to stdout

// createOutputTopic — call with a 10-second timeout context:
//   topicCtx, topicCancel := context.WithTimeout(ctx, 10*time.Second)
//   defer topicCancel()
//   createOutputTopic(topicCtx, cfg.Brokers, cfg.Topics.Sink, cfg.ProducerOptions)
// NOTE: Use ProducerOptions (not SourceOptions) — semantically correct for topic creation.
func createOutputTopic(ctx context.Context, brokers []string, topic string, authOpts []kgo.Opt) error

// setupDataDog — MUST prepend kgo.SeedBrokers to kafkaOpts for source monitor connectivity.
// MUST create tags with app name: tags := []string{fmt.Sprintf("app:%s", appName)}
func setupDataDog(brokers []string, kafkaOpts ...kgo.Opt) (*metrics.DataDogExporter, error) {
    if *ddAgentHost == "" {
        return nil, nil
    }
    tags := []string{fmt.Sprintf("app:%s", appName)}
    kafkaOpts = append([]kgo.Opt{kgo.SeedBrokers(brokers...)}, kafkaOpts...)
    srcMonitor, err := metrics.NewSourceMonitor(kafkaOpts...)
    // ... create DataDogExporter with srcMonitor, tags, *ddAgentHost, *ddInterval ...
}

// startHealthcheckServer — MUST register at explicit /healthcheck path with read/write timeouts.
func startHealthcheckServer(runner *flow.Runner, sink *sink.Buffered) {
    hc := healthcheck.NewHandler(*healthcheckLag, runner, sink)
    mux := http.NewServeMux()
    mux.Handle("/healthcheck", hc)

    server := &http.Server{
        Addr:         fmt.Sprintf(":%s", *healthcheckPort),
        Handler:      mux,
        ReadTimeout:  1 * time.Second,
        WriteTimeout: 1 * time.Second,
    }

    if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
        log.Fatalf("healthcheck server error: %v", err)
    }
}
```

### OTel Pattern

File: `cmd/otel.go`

```go
func setupKotel(ctx context.Context, endpoint, serviceName string, partition int32) ([]kgo.Opt, func(context.Context) error, error) {
    res, err := resource.New(ctx,
        resource.WithAttributes(
            semconv.ServiceName(serviceName),
            attribute.Int("partition", int(partition)),
        ),
    )
    // ... create metric exporter, meter provider, kotel service
    // Returns kotel hooks as kgo.Opt, meterProvider.Shutdown, nil
}
```

**IMPORTANT**: The OTel resource MUST include `semconv.ServiceName` and `attribute.Int("partition", ...)` for proper monitoring context.

**setupOTel wrapper** in `cmd/main.go`:

```go
func setupOTel(ctx context.Context, partition int32) (opts []kgo.Opt, shutdown func()) {
    if *ddOTLPEndpoint == "" {
        return nil, nil
    }
    kotelOpts, otelShutdown, err := setupKotel(ctx, *ddOTLPEndpoint, *ddService, partition)
    // ...
    // IMPORTANT: The returned shutdown func MUST use context.Background(), NOT the passed ctx.
    // During shutdown, ctx may already be cancelled. Using context.Background() ensures
    // OTel has time to flush remaining metrics.
    // return kotelOpts, func() { otelShutdown(context.Background()) }
}
```

---

## Namespace Pattern

File: `internal/ns/ns.go`

**SCOPE: Root entity store namespace and Reducer only.** All inverted index namespaces and sub-entity namespaces are added by sub-entity skills.

```go
import "github.com/idexx-laboratories/flow/db"

const (
    {RootEntity} db.Namespace = iota
    // TODO(sub-entity): sub-entity store namespaces will be inserted here by sub-entity skills
    // TODO(sub-entity): inverted index namespaces will be inserted here by sub-entity skills

    Reducer  // MUST remain last
)
```

**Do NOT define namespaces for inverted indexes, sub-entity stores, or sub-entity indexes.** Even though the requirements doc lists FK relationships and inverted indexes, those namespaces are created by sub-entity skills, not this skill.

---

## Proto Patterns

### Store Proto (`internal/pb/store/store.proto`)

```proto
syntax = "proto3";
package store;
option go_package = "./store";

// One message per entity (ALL entities from requirements, not just root).
message {Entity} {
    int64 id = 1 [json_name = "{entity}_id"];
    string uid = 2 [json_name = "{entity}_uid"];
    uint32 active = 3 [json_name = "{entitydata}_active"];
    int64 {fk}_id = N [json_name = "{entitydata}_{fk}"];
    int64 updated_at = LAST [json_name = "{entitydata}_time"];
}
```

Conventions: `id` → `{entity}_id`, `uid` → `{entity}_uid`, `active` → `{entitydata}_active`, FK fields match requirements table. Use `google.protobuf.Int64Value` for nullable FKs.

### Output Proto (`pb/out/out.proto`)

Always include `Pims` enum (`PIMS_EZYVET`), `Status` enum (`ACTIVE`/`INACTIVE`), `Source` message (`pims`, `organization_id`, `sap_id`). Use `google.protobuf.Timestamp` for timestamps, `google.type.Date` for dates, `repeated` for 1:N.

---

## Go Module Pattern

```
module github.com/idexx-laboratories/ezyvet-flow-{service-name}

go 1.25.3

require (
    github.com/google/go-cmp v0.7.0
    github.com/idexx-laboratories/flow v0.0.0-20260305021855-d4f5bbfc49f5
    github.com/idexx-laboratories/s3-sync v0.0.0-20260209011832-b35a89e92077
    github.com/twmb/franz-go v1.20.5
    github.com/twmb/franz-go/plugin/kotel v1.6.0
    go.opentelemetry.io/otel v1.39.0
    go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc v1.39.0
    go.opentelemetry.io/otel/sdk v1.39.0
    go.opentelemetry.io/otel/sdk/metric v1.39.0
    google.golang.org/genproto v0.0.0-20260226221140-a57be14db171
    google.golang.org/protobuf v1.36.11
)
```

Use exact versions. Indirect deps via `go mod tidy` after code is written.

---

## s3-sync Library

**`github.com/idexx-laboratories/s3-sync`** — This library does NOT have a root package. You MUST import sub-packages separately. Importing the root will cause `go mod tidy` to fail with "module found but does not contain package".

### Correct Usage

```go
import (
    "github.com/idexx-laboratories/s3-sync/s3"
    "github.com/idexx-laboratories/s3-sync/sync"
)

func awaitMount(ctx context.Context, bucket, mountPath string, interval time.Duration) {
    client, err := s3.NewClient(ctx, bucket, "")
    if err != nil {
        log.Fatalf("failed to create S3 client: %v", err)
    }
    synchronizer := sync.New(&client, mountPath, interval)
    if err := synchronizer.Synchronize(ctx); err != nil {
        log.Fatalf("sync failed: %v", err)
    }
}
```

### WRONG — Do NOT do this

```go
// WRONG: root package does not exist, will not compile
import s3sync "github.com/idexx-laboratories/s3-sync"
s3sync.AwaitMount(dir)  // does not exist
```

---

## .gitignore

```
.idea
.DS_Store
proto/*.pb.go
/coverage*
agent-specs/
```
