package ns

import "github.com/idexx-laboratories/flow/db"

const (
	Contact db.Namespace = iota
	// TODO(sub-entity): sub-entity store namespaces will be inserted here by sub-entity skills
	// TODO(sub-entity): inverted index namespaces will be inserted here by sub-entity skills

	Reducer // MUST remain last
)
