package messaging

import (
	"encoding/json"
	"testing"
)

func TestEnvelopeJSONCompatibility(t *testing.T) {
	rawData, _ := json.Marshal(map[string]any{
		"order_id":     "11111111-1111-1111-1111-111111111111",
		"student_id":   "STU001",
		"student_name": "Shanaya",
		"faculty":      "Teknik Informatika",
		"product_id":   "PRD-001",
		"product_name": "Nasi Ayam Geprek",
		"category":     "makanan",
		"qty":          2,
		"unit_price":   18000,
		"amount":       36000,
		"status":       "pending",
		"created_at":   "2026-12-08T00:00:00Z",
	})
	env := Envelope{
		EventID:    "22222222-2222-2222-2222-222222222222",
		Subject:    "kantin.order.created",
		OccurredAt: "2026-12-08T00:00:00Z",
		Producer:   "order-service",
		TraceID:    "4bf92f3577b34da6a3ce929d0e0e4736",
		RequestID:  "req-123",
		Data:       rawData,
	}
	b, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	for _, key := range []string{"event_id", "subject", "occurred_at", "producer", "trace_id", "request_id", "data"} {
		if _, ok := decoded[key]; !ok {
			t.Fatalf("missing key %s in envelope", key)
		}
	}
}
