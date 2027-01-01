package hub_test

import (
	"encoding/json"
	"testing"

	"github.com/hemfrid/keyto-hub-cli/internal/hub"
)

// A Workers project's database answer carries `postgres` three ways
// (keyto-hub lib/project-debug-shape.ts DebugD1Database): absent when it runs
// no CNPG cluster, the cluster array, or null when that read failed.
func TestDebugDatabase_WorkersPostgres(t *testing.T) {
	for _, tc := range []struct {
		name        string
		body        string
		clusters    int
		unavailable bool
	}{
		{"absent", `{"kind":"d1","status":null}`, 0, false},
		{"empty", `{"kind":"d1","status":null,"postgres":[]}`, 0, false},
		{"clusters", `{"kind":"d1","status":null,"postgres":[{"name":"acme-pg"},{"name":"acme-pg-2"}]}`, 2, false},
		{"null", `{"kind":"d1","status":null,"postgres":null}`, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var d hub.DebugDatabase
			if err := json.Unmarshal([]byte(tc.body), &d); err != nil {
				t.Fatal(err)
			}
			if d.D1 == nil {
				t.Fatal("D1 is nil for a Workers answer")
			}
			if len(d.Postgres) != tc.clusters || d.PostgresUnavailable != tc.unavailable || d.Clusters != nil {
				t.Fatalf("got Postgres=%v PostgresUnavailable=%v Clusters=%v", d.Postgres, d.PostgresUnavailable, d.Clusters)
			}
			if tc.name == "absent" && d.Postgres != nil {
				t.Fatal("absent postgres must stay nil")
			}
		})
	}
}

func TestDebugDatabase_NextJSArrayHasNoPostgres(t *testing.T) {
	var d hub.DebugDatabase
	if err := json.Unmarshal([]byte(`[{"name":"acme-pg"}]`), &d); err != nil {
		t.Fatal(err)
	}
	if len(d.Clusters) != 1 || d.D1 != nil || d.Postgres != nil || d.PostgresUnavailable {
		t.Fatalf("got %+v", d)
	}
}
