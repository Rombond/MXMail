package postfix

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	list, err := parse(strings.NewReader(`{"queue_name": "deferred", "queue_id": "A1", "arrival_time": 1700000000, "message_size": 320, "forced_expire": false, "sender": "a@example.com", "recipients": [{"address": "b@other.com", "delay_reason": "timed out"}]}
{"queue_name": "active", "queue_id": "B2", "arrival_time": 1700000001, "message_size": 1, "sender": "", "recipients": [{"address": "c@other.com"}]}
`))
	if err != nil || len(list) != 2 || list[0].Recipients[0].Reason != "timed out" || list[0].ArrivedAt != 1700000000 || list[1].Queue != "active" {
		t.Fatal(list, err)
	}
	if list, err := parse(strings.NewReader("")); err != nil || list == nil || len(list) != 0 {
		t.Fatal(list, err)
	}
	if _, err := parse(strings.NewReader("postqueue: fatal: down")); err == nil {
		t.Fatal("garbage accepted")
	}
}
