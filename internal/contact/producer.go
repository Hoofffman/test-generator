package contact

import (
	"github.com/idexx-laboratories/flow"
	"github.com/idexx-laboratories/flow/sink"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	ezyvetpb "github.com/idexx-laboratories/flow/ezyvet/pb"
	outpb "github.com/idexx-laboratories/ezyvet-flow-animal-owner/pb/out"
)

type Producer struct {
	topic          string
	sinkSchemaGUID string
	kafka          *sink.Buffered
	reducer        sink.OutputReducer
	assembler      Assembler
}

func NewProducer(assembler Assembler, kafka *sink.Buffered, topic string, reducer sink.OutputReducer, sinkSchemaGUID string) Producer {
	return Producer{
		topic:          topic,
		sinkSchemaGUID: sinkSchemaGUID,
		kafka:          kafka,
		reducer:        reducer,
		assembler:      assembler,
	}
}

func (p Producer) Produce(key *ezyvetpb.Key, meta flow.Meta) error {
	out, ok, err := p.assembler.Assemble(key, meta)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	return p.publish(out.Id, out)
}

func (p Producer) Tombstone(key string, meta flow.Meta) error {
	b := []byte(key)
	if err := p.reducer.Invalidate(b); err != nil {
		return err
	}
	headers, err := sink.ValueSchemaGUIDHeaders(p.sinkSchemaGUID)
	if err != nil {
		return err
	}
	return p.kafka.Sink(&kgo.Record{Key: b, Value: nil, Topic: p.topic, Headers: headers})
}

func (p Producer) publish(key string, value *outpb.AnimalOwner) error {
	valBytes, err := proto.Marshal(value)
	if err != nil {
		return err
	}
	b := []byte(key)
	published, err := p.reducer.Published(b, valBytes)
	if err != nil {
		return err
	}
	if published {
		return nil
	}
	headers, err := sink.ValueSchemaGUIDHeaders(p.sinkSchemaGUID)
	if err != nil {
		return err
	}
	return p.kafka.Sink(&kgo.Record{Key: b, Value: valBytes, Topic: p.topic, Headers: headers})
}
