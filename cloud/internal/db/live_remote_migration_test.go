package db_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/nexiq/signage/cloud/internal/testdb"
)

func TestLiveRemoteRollbackDoesNotInventExecutionSuccess(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO organizations (id,name,slug) VALUES ('org_remote','Remote','remote')`,
		`INSERT INTO devices (id,org_id) VALUES ('remote_device','org_remote')`,
		`INSERT INTO device_commands (org_id,id,device_id,name,status,expires_at)
		 VALUES ('org_remote','key_accepted','remote_device','key','accepted',now()+interval '1 minute')`,
	} {
		mustExec(t, pool, q)
	}
	raw, err := os.ReadFile("migrations/00032_live_remote.sql")
	if err != nil {
		t.Fatal(err)
	}
	_, down, found := strings.Cut(string(raw), "-- +goose Down")
	if !found {
		t.Fatal("missing rollback")
	}
	if _, err := pool.Exec(ctx, down); err != nil {
		t.Fatal(err)
	}
	var status string
	var completed bool
	if err := pool.QueryRow(ctx, `SELECT status,completed_at IS NOT NULL FROM device_commands WHERE id='key_accepted'`).Scan(&status, &completed); err != nil {
		t.Fatal(err)
	}
	if status != "expired" || !completed {
		t.Fatalf("rollback invented or retained an uncertain result: %s completed=%v", status, completed)
	}
}
