package engine

import (
	"context"
	"testing"

	"github.com/PdYrust/XuiFactor/internal/store"
)

// Two inbound scopes share a client. Pausing everything and resuming must bring
// both back: the overlap is resolved per tick, it is not a resume conflict.
func TestResumeAllRestoresScopesThatShareAClient(t *testing.T) {
	ctx := context.Background()
	svc, st, dbPath := newBulkService(t, []bulkTraffic{
		{id: 1, inboundID: 1, enable: 1, email: "a@example.com"},
	})
	defer st.Close()
	db := openBulkDB(t, dbPath)
	execBulkSQL(t, db, "INSERT OR IGNORE INTO inbounds(id) VALUES(2)")
	execBulkSQL(t, db, "INSERT INTO client_inbounds(client_id, inbound_id) SELECT id, 2 FROM clients WHERE email = 'a@example.com'")
	db.Close()

	for _, inbound := range []int64{1, 2} {
		id := inbound
		if _, err := svc.EnableAll(ctx, EnableAllRequest{InboundID: &id, Factor: "1.5"}); err != nil {
			t.Fatalf("enable-all %d: %v", inbound, err)
		}
	}
	active := countBulkRules(t, dbPath, store.StateActive)
	if active != 2 {
		t.Fatalf("active rules before pause = %d, want 2", active)
	}
	if _, err := svc.PauseAll(ctx, BulkSelector{}); err != nil {
		t.Fatalf("pause all: %v", err)
	}
	result, err := svc.ResumeAll(ctx, BulkSelector{})
	if err != nil {
		t.Fatalf("resume all: %v", err)
	}
	if result.Changed != 2 || result.Conflicts != 0 {
		t.Fatalf("result = %#v, want changed 2 conflicts 0", result)
	}
}
