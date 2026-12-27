package daemon

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/PdYrust/XuiFactor/internal/config"
	"github.com/PdYrust/XuiFactor/internal/engine"
	"github.com/PdYrust/XuiFactor/internal/store"
)

func applyMessages(t *testing.T, dbPath string) []string {
	t.Helper()
	db := openTickDB(t, dbPath)
	defer db.Close()
	rows, err := db.Query(`SELECT message FROM xui_factor_events WHERE event_type=? ORDER BY id`, store.EventTrafficApply)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			t.Fatal(err)
		}
		out = append(out, m)
	}
	return out
}

func TestTrafficApplyRowsAreAggregatedPerWindow(t *testing.T) {
	ctx := context.Background()
	h := newTickHarness(t, []testTraffic{{id: 1, inboundID: 1, email: "a@example.com"}})
	defer h.store.Close()
	clock := int64(1_700_000_000) / applyEventWindow * applyEventWindow
	h.runner.now = func() time.Time { return time.Unix(clock, 0) }
	ib := int64(1)
	if _, err := h.engine.EnableAll(ctx, engine.EnableAllRequest{Factor: "2", InboundID: &ib}); err != nil {
		t.Fatal(err)
	}

	var counter int64
	tick := func() {
		t.Helper()
		db := openTickDB(t, h.dbPath)
		execTickSQL(t, db, `UPDATE client_traffics SET up=up+10, down=down+20 WHERE id=1`)
		db.Close()
		if _, err := h.runner.Tick(ctx); err != nil {
			t.Fatal(err)
		}
		clock += 5
		counter++
	}
	for i := 0; i < 3; i++ {
		tick()
	}
	want := "traffic id 1 inbound 1 email a@example.com extra_up=30 extra_down=60 ticks=3"
	if got := applyMessages(t, h.dbPath); len(got) != 1 || got[0] != want {
		t.Fatalf("messages = %q, want one %q", got, want)
	}
	assertCounters(t, h.dbPath, 1, 60, 120)

	impact, err := h.store.TrafficImpact(ctx, store.EventFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if impact.Applications != 3 || impact.ExtraBytes != 90 {
		t.Fatalf("impact = %+v, want 3 applications and 90 bytes", impact)
	}

	clock += applyEventWindow // next window starts a new row
	tick()
	if got := applyMessages(t, h.dbPath); len(got) != 2 || !strings.HasSuffix(got[1], "extra_up=10 extra_down=20 ticks=1") {
		t.Fatalf("messages after window = %q", got)
	}

	db := openTickDB(t, h.dbPath) // cleanup removed the rows under the running daemon
	execTickSQL(t, db, `DELETE FROM xui_factor_events WHERE event_type=?`, store.EventTrafficApply)
	db.Close()
	tick()
	if got := applyMessages(t, h.dbPath); len(got) != 1 || !strings.HasSuffix(got[0], "extra_up=10 extra_down=20 ticks=1") {
		t.Fatalf("messages after prune = %q", got)
	}
}

func TestEventOnceUsesMessageIndexAndStaysSingle(t *testing.T) {
	ctx := context.Background()
	h := newTickHarness(t, []testTraffic{{id: 1, inboundID: 1, email: "legacy@example.com"}})
	defer h.store.Close()
	db := openTickDB(t, h.dbPath)
	execTickSQL(t, db, `INSERT INTO client_inbounds(client_id, inbound_id) VALUES(1, 2)`)
	db.Close()
	ib := int64(1)
	if _, err := h.engine.EnableAll(ctx, engine.EnableAllRequest{Factor: "2", InboundID: &ib}); err != nil {
		t.Fatal(err)
	}
	h.runner.cfg.MultiInboundPolicy = config.MultiInboundLegacyOwner
	for i := 0; i < 5; i++ {
		if _, err := h.runner.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if got := countEvents(t, h.dbPath, store.EventMultiInboundResolved); got != 1 {
		t.Fatalf("resolved events = %d, want 1", got)
	}

	db = openTickDB(t, h.dbPath)
	defer db.Close()
	var a, b, c int
	var plan string
	if err := db.QueryRow(`EXPLAIN QUERY PLAN SELECT 1 FROM xui_factor_events
		WHERE rule_id = ? AND event_type = ? AND substr(message, 1, 200) = substr(?, 1, 200) AND message = ? LIMIT 1`,
		1, "x", "y", "y").Scan(&a, &b, &c, &plan); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plan, "idx_xui_factor_events_once") || !strings.Contains(plan, "<expr>=?") {
		t.Fatalf("lookup plan = %q", plan)
	}
}
