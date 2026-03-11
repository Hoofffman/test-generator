package contact

import (
	"github.com/idexx-laboratories/flow"
	"github.com/idexx-laboratories/flow/ezyvet"
	ezyvetpb "github.com/idexx-laboratories/flow/ezyvet/pb"
	"github.com/idexx-laboratories/flow/store"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	storepb "github.com/idexx-laboratories/ezyvet-flow-animal-owner/internal/pb/store"
)

// Producer interface — defined in consumer package, implemented by producer package.
type ConsumerProducer interface {
	Produce(key *ezyvetpb.Key, meta flow.Meta) error
	Tombstone(key string, meta flow.Meta) error
}

type Consumer struct {
	src      *flow.Source
	store    store.Proto
	// TODO(sub-entity): inverted index fields will be added by sub-entity skills
	producer ConsumerProducer
}

func NewConsumer(src *flow.Source, store store.Proto, producer ConsumerProducer) *Consumer {
	// TODO(sub-entity): index parameters will be added to NewConsumer by sub-entity skills
	return &Consumer{
		src:      src,
		store:    store,
		producer: producer,
	}
}

// Consume implements flow.Consumer.
func (c *Consumer) Consume(record *kgo.Record, meta flow.Meta) error {
	key, val, err := toKeyAndValue(record)
	if err != nil {
		return err
	}

	if !c.filter(key, val, meta) {
		return nil
	}

	var persisted storepb.Contact
	found, err := c.store.Get(key, &persisted)
	if err != nil {
		return err
	}

	if err := c.indexRelations(key, getPersistedPtr(found, &persisted), val); err != nil {
		return err
	}

	if err := c.store.Persist(key, val); err != nil {
		return err
	}

	if val == nil {
		if !found {
			return nil
		}
		return c.producer.Tombstone(persisted.Uid, meta)
	}

	return c.producer.Produce(key, meta)
}

func (c *Consumer) Source() *flow.Source { return c.src }

// toKeyAndValue extracts key from record headers and unmarshals value from record.
func toKeyAndValue(record *kgo.Record) (*ezyvetpb.Key, *storepb.Contact, error) {
	key, err := ezyvet.KeyFromHeaders(record.Headers)
	if err != nil {
		return nil, nil, err
	}

	if len(record.Value) == 0 || string(record.Value) == "null" {
		return key, nil, nil
	}

	var val storepb.Contact
	if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(record.Value, &val); err != nil {
		return nil, nil, err
	}
	return key, &val, nil
}

// filter rejects records with missing required fields.
func (c *Consumer) filter(key *ezyvetpb.Key, val *storepb.Contact, meta flow.Meta) bool {
	if val == nil {
		return true // tombstones pass filter
	}
	if val.Uid == "" {
		meta.Logger.Debug("dropping contact with empty UID", "key", key)
		return false
	}
	return true
}

// indexRelations updates inverted indexes using the extensible indexEntry pattern.
func (c *Consumer) indexRelations(key *ezyvetpb.Key, persisted, received *storepb.Contact) error {
	type indexEntry struct {
		index store.ProtoInvertedIndex
		fk    func(*ezyvetpb.Key, *storepb.Contact) *ezyvetpb.Key
	}
	var entries []indexEntry // empty for root entity only; sub-entity skills append entries here

	for _, e := range entries {
		if err := e.index.Index(e.fk(key, persisted), e.fk(key, received), key); err != nil {
			return err
		}
	}
	return nil
}

// emit propagates changes through an inverted index.
func (c *Consumer) emit(index store.ProtoInvertedIndex, key *ezyvetpb.Key, tombstone bool, meta flow.Meta) error {
	if tombstone {
		return index.InvalidatePrefix(key)
	}
	return index.Scan(key, func(childBytes []byte) error {
		var childKey ezyvetpb.Key
		if err := proto.Unmarshal(childBytes, &childKey); err != nil {
			return err
		}
		return c.producer.Produce(&childKey, meta)
	})
}

func getPersistedPtr(found bool, persisted *storepb.Contact) *storepb.Contact {
	if !found {
		return nil
	}
	return persisted
}
