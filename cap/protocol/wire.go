package protocol

type Event struct {
	Name   string         `json:"name"`
	Fields map[string]any `json:"fields"`
}

type ObjectRequest struct {
	ID      string  `json:"id,omitempty"`
	Owner   string  `json:"owner,omitempty"`
	Version int     `json:"version"`
	Type    string  `json:"type"`
	Op      string  `json:"op"`
	Key     string  `json:"key"`
	Value   []byte  `json:"value,omitempty"`
	Gas     *uint64 `json:"gas"`
}
type ObjectResponse struct {
	Owner   string `json:"owner,omitempty"`
	Version int    `json:"version"`
	OK      *bool  `json:"ok"`
	Exists  *bool  `json:"exists"`
	Value   []byte `json:"value"`
	Error   string `json:"error,omitempty"`
}

type CrossCallRequest struct {
	Version  int     `json:"version"`
	Type     string  `json:"type"`
	Address  string  `json:"address"`
	Function string  `json:"function"`
	Args     []any   `json:"args"`
	Gas      *uint64 `json:"gas"`
	Events   []Event `json:"events,omitempty"`
}
type CrossCallResponse struct {
	Version int     `json:"version"`
	OK      *bool   `json:"ok"`
	Result  []byte  `json:"result"`
	Gas     *uint64 `json:"gas"`
}
