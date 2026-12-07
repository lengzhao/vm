package artifact

// PolicyGuarantees records execution properties promised by a trusted policy.
// This declaration is not a proof; extension implementations remain trusted.
type PolicyGuarantees struct {
	Deterministic bool `json:"deterministic,omitempty"`
}
