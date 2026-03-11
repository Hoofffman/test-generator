package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/idexx-laboratories/flow"
	"github.com/idexx-laboratories/flow/admin"
	"github.com/idexx-laboratories/flow/auth"
	"github.com/idexx-laboratories/flow/backup"
	"github.com/idexx-laboratories/flow/db"
	"github.com/idexx-laboratories/flow/ezyvet"
	"github.com/idexx-laboratories/flow/healthcheck"
	"github.com/idexx-laboratories/flow/metrics"
	"github.com/idexx-laboratories/flow/partitioner"
	"github.com/idexx-laboratories/flow/sink"
	s3client "github.com/idexx-laboratories/s3-sync/s3"
	s3sync "github.com/idexx-laboratories/s3-sync/sync"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/idexx-laboratories/ezyvet-flow-animal-owner/config"
	"github.com/idexx-laboratories/ezyvet-flow-animal-owner/internal"
)

const (
	appName     = "ezyvet-animal-owner"
	ddNamespace = "flow"
)

var (
	workerName   = flag.String("worker_name", "", "K8s worker name, used to extract partition number")
	excludeSites = flag.String("exclude_sites", "", "Comma-separated site UIDs to exclude")
	brokers      = flag.String("brokers", "", "Comma-separated broker addresses")

	contactTopic                     = flag.String("contact_topic", "ezyvet.database.contact", "Contact input topic")
	animalTopic                      = flag.String("animal_topic", "ezyvet.database.animal", "Animal input topic")
	hospitalTopic                    = flag.String("hospital_topic", "ezyvet.database.hospital", "Hospital input topic")
	addressTopic                     = flag.String("address_topic", "ezyvet.database.address", "Address input topic")
	emailPhoneTopic                  = flag.String("email_phone_topic", "ezyvet.database.emailphone", "EmailPhone input topic")
	contactTitleTopic                = flag.String("contact_title_topic", "ezyvet.database.contacttitle", "ContactTitle input topic")
	countryTopic                     = flag.String("country_topic", "ezyvet.database.country", "Country input topic")
	emailPhoneTypeTopic              = flag.String("email_phone_type_topic", "ezyvet.database.emailphonetype", "EmailPhoneType input topic")
	subscriptionGroupTopic           = flag.String("subscription_group_topic", "ezyvet.database.subscriptiongroup", "SubscriptionGroup input topic")
	emailPhoneSubscriptionGroupTopic = flag.String("email_phone_subscription_group_topic", "ezyvet.database.emailphonesubscriptiongroup", "EmailPhoneSubscriptionGroup input topic")
	sinkTopic                        = flag.String("sink_topic", "", "Output topic name")
	sinkSchemaGUID                   = flag.String("sink_schema_guid", "", "Schema GUID for sink records")

	dbRootDir        = flag.String("db_root_dir", "", "Base data path where DBs are located")
	dbCacheSizeMB    = flag.Int("db_cache_size_mb", 16, "DB cache size in MB")
	dbMemTableSizeMB = flag.Int("db_memtable_size_mb", 16, "DB memtable size in MB")
	dbNumMemtables   = flag.Int("db_num_memtables", 2, "Number of memtables")
	dbCompactors     = flag.Int("db_compactors", 1, "Number of compactors")

	backupDir                = flag.String("backup_dir", "", "Backup directory path")
	backupTieredDir          = flag.String("backup_tiered_dir", "", "Tiered archive directory path")
	backupInterval           = flag.Duration("backup_interval", 5*time.Minute, "Interval between backups")
	backupMaxCheckpoints     = flag.Int("backup_max_checkpoints", 24, "Maximum number of checkpoints to keep")
	backupTieredArchInterval = flag.Duration("backup_tiered_arch_interval", 1*time.Hour, "Minimum interval between tiered archive uploads")

	runnerMaxBatches   = flag.Int("runner_max_batches", 20, "Maximum batches before backing up and switching consumer")
	runnerBatchWorkers = flag.Int("runner_batch_workers", 1, "Number of batch workers")

	ddService      = flag.String("dd_service", appName, "DataDog service name")
	ddAgentHost    = flag.String("dd_agent_host", "", "DataDog agent host")
	ddOTLPEndpoint = flag.String("dd_otlp_grpc_endpoint", "", "OTel OTLP gRPC endpoint")
	ddInterval     = flag.Duration("dd_interval", 5*time.Second, "DataDog reporting interval")

	rateLoggerInterval = flag.Duration("rate_logger_interval", 1*time.Minute, "Rate logging middleware interval")
	logLevel           = flag.Int("log_level", 0, "Log level (int). 0 = INFO")

	s3SyncBucket  = flag.String("s3_sync_bucket", "", "S3 bucket for sync")
	s3SyncTimeout = flag.Duration("s3_sync_timeout", 2*time.Minute, "S3 sync timeout")

	healthcheckPort = flag.String("healthcheck_port", "8080", "Healthcheck server port")
	healthcheckLag  = flag.Duration("healthcheck_lag", 1*time.Minute, "Max duration since last execution before unhealthy")
)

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

	authOpts, err := auth.IAMSASLOpts(ctx)
	if err != nil {
		log.Fatalf("failed to get auth opts: %v", err)
	}

	runnerCfg := flow.DefaultRunnerConfig()
	runnerCfg.MaxBatches = *runnerMaxBatches
	runnerCfg.BatchWorkers = *runnerBatchWorkers

	tieredDir := filepath.Join(*backupTieredDir, strconv.Itoa(partition))

	var excludedSitesList []string
	if *excludeSites != "" {
		excludedSitesList = strings.Split(*excludeSites, ",")
	}

	cfg := config.App{
		Brokers:   strings.Split(*brokers, ","),
		Partition: partition,
		Topics: config.Topics{
			Contact:                     *contactTopic,
			Animal:                      *animalTopic,
			Hospital:                    *hospitalTopic,
			Address:                     *addressTopic,
			EmailPhone:                  *emailPhoneTopic,
			ContactTitle:                *contactTitleTopic,
			Country:                     *countryTopic,
			EmailPhoneType:              *emailPhoneTypeTopic,
			SubscriptionGroup:           *subscriptionGroupTopic,
			EmailPhoneSubscriptionGroup: *emailPhoneSubscriptionGroupTopic,
			Sink:                        *sinkTopic,
		},
		SinkSchemaGUID:  *sinkSchemaGUID,
		SourceOptions:   append(flow.DefaultSourceOpts(), authOpts...),
		ProducerOptions: append(flow.DefaultProducerOpts(), authOpts...),
		DBRootDir:       *dbRootDir,
		DBOptions:       dbOptions,
		BackupCfg: backup.Config{
			Dir:                   *backupDir,
			TieredDir:             tieredDir,
			MaxCheckpoints:        *backupMaxCheckpoints,
			TieredArchiveInterval: *backupTieredArchInterval,
			Interval:              *backupInterval,
		},
		ExcludedSites:   excludedSitesList,
		RunnerCfg:       runnerCfg,
		BufferedSinkCfg: sink.DefaultBufferedConfig(),
	}

	run(ctx, cfg)
}

func run(ctx context.Context, cfg config.App) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	topicCtx, topicCancel := context.WithTimeout(ctx, 10*time.Second)
	if err := createOutputTopic(topicCtx, cfg.Brokers, cfg.Topics.Sink, cfg.ProducerOptions); err != nil {
		log.Fatalf("failed to create output topic: %v", err)
	}
	topicCancel()

	dd, ddErrs, err := setupDataDog(cfg.Brokers, cfg.SourceOptions...)
	if err != nil {
		log.Fatalf("failed to setup DataDog: %v", err)
	}
	if ddErrs != nil {
		go consumeErrorsFor("datadog", ddErrs)
	}

	kotelOpts, otelShutdown := setupOTel(ctx, int32(cfg.Partition))
	if otelShutdown != nil {
		defer otelShutdown()
	}

	sourceOpts := append(cfg.SourceOptions, kotelOpts...)
	producerOpts := append(cfg.ProducerOptions, kotelOpts...)

	part, partErrs := partitioner.NewStatic(cfg.Partition)
	go consumeErrorsFor("partitioner", partErrs)

	sourceClient, err := flow.NewSourceClient(cfg.Brokers, sourceOpts...)
	if err != nil {
		log.Fatalf("failed to create source client: %v", err)
	}
	defer sourceClient.Close()

	kafkaProducer, err := flow.NewKafkaProducer(cfg.Brokers, part, producerOpts...)
	if err != nil {
		log.Fatalf("failed to create kafka producer: %v", err)
	}
	defer kafkaProducer.Close()

	bufSink, sinkErrs := sink.NewBuffered(cfg.BufferedSinkCfg, kafkaProducer)
	go consumeErrorsFor("buffered-sink", sinkErrs)

	archiver, archiverErrs := backup.NewArchiver(cfg.BackupCfg.TieredDir)
	go consumeErrorsFor("archiver", archiverErrs)
	go archiver.Run(ctx)

	rateLogger := metrics.NewRateLogger(ctx, *rateLoggerInterval)
	middlewares := []flow.PreProcessMiddleware{
		rateLogger.Middleware,
		ezyvet.SiteExcluder(cfg.ExcludedSites),
	}

	runner, err := internal.NewRunner(ctx, cfg, archiver, dd, bufSink, sourceClient, middlewares...)
	if err != nil {
		log.Fatalf("failed to create runner: %v", err)
	}

	if dd != nil {
		go dd.Run(ctx)
	}

	go func() {
		if err := runner.Run(ctx); err != nil {
			log.Fatalf("runner error: %v", err)
		}
	}()

	startHealthcheckServer(runner, bufSink)
}

func createOutputTopic(ctx context.Context, brokerAddrs []string, topic string, authOpts []kgo.Opt) error {
	return admin.CreateTopic(ctx, brokerAddrs, topic, admin.DefaultTopicConfig(), authOpts...)
}

func setupDataDog(brokerAddrs []string, kafkaOpts ...kgo.Opt) (*metrics.DataDogExporter, <-chan error, error) {
	if *ddAgentHost == "" {
		return nil, nil, nil
	}
	tags := []string{fmt.Sprintf("app:%s", appName)}
	kafkaOpts = append([]kgo.Opt{kgo.SeedBrokers(brokerAddrs...)}, kafkaOpts...)
	srcMonitor, err := metrics.NewSourceMonitor(kafkaOpts...)
	if err != nil {
		return nil, nil, err
	}
	dd, ddErrs, err := metrics.NewDataDogExporter(*ddAgentHost, ddNamespace, tags, *ddInterval, srcMonitor)
	if err != nil {
		return nil, nil, err
	}
	return dd, ddErrs, nil
}

func setupOTel(ctx context.Context, partition int32) (opts []kgo.Opt, shutdown func()) {
	if *ddOTLPEndpoint == "" {
		return nil, nil
	}
	kotelOpts, otelShutdown, err := setupKotel(ctx, *ddOTLPEndpoint, *ddService, partition)
	if err != nil {
		log.Fatalf("failed to setup OTel: %v", err)
	}
	return kotelOpts, func() { otelShutdown(context.Background()) }
}

func startHealthcheckServer(runner *flow.Runner, bufSink *sink.Buffered) {
	hc := healthcheck.NewHandler(*healthcheckLag, runner, bufSink)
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

func consumeErrorsFor(component string, errs <-chan error) {
	for err := range errs {
		slog.With("component", component).Error("error", "error", err)
		panic(fmt.Sprintf("%s error: %v", component, err))
	}
}

func setupLogger(level int) {
	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.Level(level),
	})
	slog.SetDefault(slog.New(handler))
}

func awaitMount(ctx context.Context, bucket, mountPath string, interval time.Duration) {
	client, err := s3client.NewClient(ctx, bucket, "")
	if err != nil {
		log.Fatalf("failed to create S3 client: %v", err)
	}
	synchronizer := s3sync.New(&client, mountPath, interval)
	if err := synchronizer.Synchronize(ctx); err != nil {
		log.Fatalf("sync failed: %v", err)
	}
}
