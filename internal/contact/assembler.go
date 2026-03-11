package contact

import (
	"time"

	"github.com/idexx-laboratories/flow"
	"github.com/idexx-laboratories/flow/store"
	"google.golang.org/genproto/googleapis/type/date"
	"google.golang.org/protobuf/types/known/timestamppb"

	ezyvetpb "github.com/idexx-laboratories/flow/ezyvet/pb"
	outpb "github.com/idexx-laboratories/ezyvet-flow-animal-owner/pb/out"
	storepb "github.com/idexx-laboratories/ezyvet-flow-animal-owner/internal/pb/store"
)

type Assembler struct {
	store store.Proto // Root entity store ONLY
	// TODO(sub-entity): sub-entity stores and indexes will be added by sub-entity skills
}

func NewAssembler(store store.Proto) Assembler {
	return Assembler{store: store}
}

func (a Assembler) Assemble(key *ezyvetpb.Key, meta flow.Meta) (*outpb.AnimalOwner, bool, error) {
	type assembler struct {
		name string
		fn   func(*outpb.AnimalOwner, *ezyvetpb.Key, *storepb.Contact, flow.Meta) (bool, int64, error)
	}
	var assemblers []assembler // empty for root entity only; sub-entity skills append entries here

	var contact storepb.Contact
	found, err := a.store.Get(key, &contact)
	if err != nil || !found {
		return nil, false, err
	}

	out, err := a.assembleContact(key, &contact)
	if err != nil || out == nil {
		return nil, false, err
	}

	var latestUpdatedAt int64
	for _, a := range assemblers {
		ok, updatedAt, err := a.fn(out, key, &contact, meta)
		if err != nil {
			return nil, false, err
		}
		if !ok {
			meta.Logger.Debug("skipping emission", "assembler", a.name, "key", key)
			return nil, false, nil
		}
		latestUpdatedAt = max(latestUpdatedAt, updatedAt)
	}

	out.ModifiedAt = timestamppb.New(time.Unix(max(latestUpdatedAt, contact.UpdatedAt), 0))

	return out, true, nil
}

func (a Assembler) assembleContact(key *ezyvetpb.Key, contact *storepb.Contact) (*outpb.AnimalOwner, error) {
	status, err := outpb.NumericActiveToStatus(contact.Active)
	if err != nil {
		return nil, err
	}

	out := &outpb.AnimalOwner{
		Source: &outpb.Source{
			Pims:           outpb.Pims_PIMS_EZYVET,
			OrganizationId: key.SiteUid,
			// TODO(sub-entity): SapId set by hospital sub-entity assembler
		},
		Id:       contact.Uid,
		LegacyId: key.Id,
		Status:   status,

		FirstName:   contact.FirstName,
		LastName:    contact.LastName,
		DateOfBirth: formatDateOfBirth(contact.DateOfBirth),
		Notes:       contact.Notes,
		Code:        contact.Code,

		CreatedAt: timestamppb.New(time.Unix(contact.CreatedAt, 0)),

		// TODO(sub-entity): Title set by contact_title sub-entity assembler
		// TODO(sub-entity): PrimaryHospitalId set by hospital sub-entity assembler
		// TODO(sub-entity): Addresses set by address sub-entity assembler
		// TODO(sub-entity): ContactMethod set by emailphone sub-entity assembler
	}

	return out, nil
}

func formatDateOfBirth(timestamp int64) *date.Date {
	if timestamp <= 0 {
		return nil
	}
	t := time.Unix(timestamp, 0).UTC()
	return &date.Date{
		Year:  int32(t.Year()),
		Month: int32(t.Month()),
		Day:   int32(t.Day()),
	}
}
