package contact

// FK helper functions will be added by sub-entity skills.
// Each sub-entity skill adds one function per FK relationship it indexes.
//
// Example pattern (added by sub-entity skills):
//   func hospitalFK(key *ezyvetpb.Key, entity *storepb.Contact) *ezyvetpb.Key {
//       if entity == nil || entity.HospitalId == 0 { return nil }
//       return &ezyvetpb.Key{SiteUid: key.SiteUid, Id: entity.HospitalId}
//   }
