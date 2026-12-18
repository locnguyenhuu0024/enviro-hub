//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"reflect"
	"strconv"
	"testing"
)

func TestTask06bDeliveryDetail(t *testing.T) {
	pool, handler := task06API(t)
	spec := loadOpenAPI(t)
	const alerts = "/api/v1/alerts"
	const detailPath = alerts + "/{id}"
	rule := decodeTask06[struct{ ID int64 }](t,
		task06Request(handler, "POST", "/api/v1/alert-rules", "application/json", validRuleBody).Body.Bytes())
	id := task06Event(t, pool, rule.ID, "dht11")
	emptyID := task06Event(t, pool, rule.ID, "other")
	target := alerts + "/" + strconv.FormatInt(id, 10)

	// Insert in reverse chronological order to exercise the created_at sort.
	_, err := pool.Exec(context.Background(), `INSERT INTO notification_deliveries
 (alert_event_id, channel, kind, status, attempts, last_error, created_at, next_attempt_at, sent_at)
 VALUES ($1,'telegram','resolved','sent',1,NULL,'2026-12-17 19:02:00+07','2026-12-17 19:02:00+07','2026-12-17 19:03:00+07'),
        ($1,'telegram','fired','suppressed',0,'cooldown','2026-12-17 19:01:00+07','2026-12-17 19:01:00+07',NULL),
        (NULL,'telegram','test','pending',0,NULL,now(),now(),NULL)`, id)
	if err != nil {
		t.Fatal(err)
	}
	res := task06Request(handler, "GET", target, "", "")
	assertOpenAPIResponse(t, spec, "GET", detailPath, 200, res)
	detail := decodeTask06[map[string]json.RawMessage](t, res.Body.Bytes())
	want := decodeTask06[[]map[string]any](t, []byte(`[
 {"channel":"telegram","kind":"fired","status":"suppressed","attempts":0,"last_error":"cooldown","created_at":"2026-12-17T12:01:00Z","next_attempt_at":"2026-12-17T12:01:00Z","sent_at":null},
 {"channel":"telegram","kind":"resolved","status":"sent","attempts":1,"last_error":null,"created_at":"2026-12-17T12:02:00Z","next_attempt_at":"2026-12-17T12:02:00Z","sent_at":"2026-12-17T12:03:00Z"}
]`))
	if got := decodeTask06[[]map[string]any](t, detail["deliveries"]); !reflect.DeepEqual(got, want) {
		t.Errorf("deliveries = %v, want %v", got, want)
	}
	empty := task06Request(handler, "GET", alerts+"/"+strconv.FormatInt(emptyID, 10), "", "")
	assertOpenAPIResponse(t, spec, "GET", detailPath, 200, empty)
	if got := decodeTask06[map[string]json.RawMessage](t, empty.Body.Bytes()); string(got["deliveries"]) != "[]" {
		t.Error("expected an empty deliveries array")
	}
	list := task06Request(handler, "GET", alerts, "", "")
	assertOpenAPIResponse(t, spec, "GET", alerts, 200, list)
	for _, event := range decodeTask06[struct{ Items []map[string]json.RawMessage }](t, list.Body.Bytes()).Items {
		if _, ok := event["deliveries"]; ok {
			t.Error("list returned deliveries")
		}
	}
	ack := task06Request(handler, "POST", target+"/ack", "", "")
	assertOpenAPIResponse(t, spec, "POST", detailPath+"/ack", 200, ack)
	if _, ok := decodeTask06[map[string]json.RawMessage](t, ack.Body.Bytes())["deliveries"]; ok {
		t.Error("ack returned deliveries")
	}
}
