package internal

import (
	"context"

	"github.com/idexx-laboratories/flow"
	"github.com/idexx-laboratories/flow/backup"
	"github.com/idexx-laboratories/flow/metrics"
	"github.com/idexx-laboratories/flow/sink"
	"github.com/idexx-laboratories/flow/store"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/idexx-laboratories/ezyvet-flow-animal-owner/config"
	"github.com/idexx-laboratories/ezyvet-flow-animal-owner/internal/contact"
	"github.com/idexx-laboratories/ezyvet-flow-animal-owner/internal/ns"
)

func NewRunner(ctx context.Context, cfg config.App, archiver backup.Archiver, dd *metrics.DataDogExporter, bufSink *sink.Buffered, sourceClient *kgo.Client, middlewares ...flow.PreProcessMiddleware) (*flow.Runner, error) {
	database, offsetMap, err := backup.Restore(cfg.BackupCfg.Dir, cfg.BackupCfg.TieredDir, cfg.DBRootDir, cfg.DBOptions...)
	if err != nil {
		return nil, err
	}

	// TODO(sub-entity): inverted indexes will be added by sub-entity skills

	contactStore := store.NewProto(database, ns.Contact)
	// TODO(sub-entity): sub-entity stores will be added by sub-entity skills

	contactSource, err := flow.NewSource(sourceClient, cfg.Topics.Contact, cfg.Partition, dd)
	if err != nil {
		return nil, err
	}
	// TODO(sub-entity): sub-entity sources will be added by sub-entity skills

	reducer := sink.NewOutputReducer(database, ns.Reducer)

	go bufSink.Run(ctx)

	assembler := contact.NewAssembler(contactStore)
	producer := contact.NewProducer(assembler, bufSink, cfg.Topics.Sink, reducer, cfg.SinkSchemaGUID)
	contactConsumer := contact.NewConsumer(contactSource, contactStore, producer)

	group, err := flow.NewConsumerGroup(ctx, database, cfg.BackupCfg, archiver, offsetMap, contactConsumer)
	if err != nil {
		return nil, err
	}
	// TODO(sub-entity): sub-entity consumers will be added to consumer group by sub-entity skills

	return flow.NewRunner([]*flow.ConsumerGroup{group}, bufSink.Flush, cfg.RunnerCfg, middlewares), nil
}
