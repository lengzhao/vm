package gosource

// SourcePolicy is one versioned source-acceptance policy. Its ID identifies
// semantics, rather than encoding an implementation or a security guarantee.
type SourcePolicy interface {
	Review(*Source) error
	ID() string
}
