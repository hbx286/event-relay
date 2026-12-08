package webhook

import "encoding/json"

type Payload struct {
	EventID   string          `json:"event_id"`
	EventType string          `json:"type"`
	Data      json.RawMessage `json:"data"`
}
