package architecture

import (
	"go/parser"
	"go/token"
	"testing"
)

func TestModuleFirstLayouts(t *testing.T) {
	for _, tc := range []struct {
		dir, source string
		allowed     bool
	}{
		{"internal/app/internal/postgres", `import "context"`, false},
		{"internal/app/workload/internal/postgres", `import "context"`, false},
		{"internal/" + workloadPostgresPath, `import "github.com/jackc/pgx/v5/pgxpool"
const query = "SELECT count(*) FROM outbox_jobs"`, true},
		{"internal/modules/geo/application/query", `import "context"`, true},
		{"internal/modules/publicconfig/application/query", "type Settings struct { ID string `json:\"id\"` }", false},
		{"internal/modules/geo/transport/http", "type Response struct { ID string `json:\"id\"` }", true},
		{"internal/modules/geo/internal/application/query", `import "context"`, false},
		{"internal/modules/geo/application/query/internal/helper", `import "context"`, false},
		{"internal/modules/publicconfig/application/query", `import "` + modules + `geo/contract"`, true},
		{"internal/modules/publicconfig/application/query", `import "` + modules + `geo/application/query"`, false},
		{"internal/modules/participants/wiring/postgres", `import "` + modules + `responders"`, false},
		{"internal/modules/participants/wiring/postgres", `import "` + modules + `responders/wiring/postgres"`, true},
		{"internal/modules/participants/wiring/postgres", `import "` + modules + `responders/infrastructure/postgres"`, false},
		{"internal/modules/responders/internal/application/command", `import "context"`, false},
		{"internal/modules/responders/application/command/internal/helper", `import "context"`, false},
		{"internal/modules/responders/application/command", `import "` + modules + responderFingerprintPath + `"`, true},
		{"internal/modules/responders/transport/http", `import "` + modules + responderFingerprintPath + `"`, false},
		{"internal/modules/responders", `import "` + modules + responderFingerprintPath + `"`, false},
		{"internal/modules/responders/application/command", "type Input struct { Value string `json:\"value\"` }", false},
		{"internal/modules/" + responderFingerprintPath, "type Input struct { Value string `json:\"value\"` }", true},
		{"internal/modules/responders", `import "github.com/jackc/pgx/v5/pgxpool"`, false},
		{"internal/modules/responders/wiring/postgres", `import "github.com/jackc/pgx/v5/pgxpool"`, true},
		{"internal/modules/responders/wiring/postgres", `const q = "SELECT id FROM responder_profiles"`, false},
		{"internal/app", `import "` + modules + `responders/wiring/postgres"`, true},
		{"internal/app", `import "` + modules + `responders/infrastructure/postgres/staff"`, false},
		{"internal/modules/staff/internal/infrastructure/postgres", `import "` + modules + `responders/wiring/postgres"`, false},
		{"internal/modules/staff/internal/infrastructure/postgres", `import "` + modules + `responders/contract"`, true},
		{"internal/modules/participants/wiring/postgres", `import "` + modules + `responders/contract"`, true},
		{"internal/modules/participants/wiring/postgres", `import "` + modules + `geo/contract"`, true},
		{"internal/modules/participants/wiring/postgres", `import "` + modules + `cases/contract"`, true},
		{"internal/modules/participants/wiring/postgres", `import "` + modules + `notifications/contract"`, true},
		{"internal/modules/participants/wiring/postgres", `import "` + modules + `identity"`, false},
		{"internal/modules/participants/wiring/postgres", `import "` + modules + `cases"`, false},
		{"internal/modules/participants/wiring/postgres", `import "` + modules + `geo/wiring/postgres"`, false},
		{"internal/modules/participants/wiring/postgres", `import "` + modules + `notifications"`, false},
		{"internal/modules/participants/application", `import "` + modules + `responders"`, false},
		{"internal/modules/participants/internal/application", `import "context"`, false},
		{"internal/app", `import "` + modules + `participants/wiring/postgres"`, true},
		{"internal/modules/rescue/wiring/postgres", `import "` + modules + `cases"`, true},
		{"internal/modules/rescue/wiring/postgres", `import "` + modules + `messaging/wiring/postgres"`, true},
		{"internal/modules/rescue/wiring/postgres", `import "` + modules + `messaging"`, false},
		{"internal/modules/rescue/wiring/postgres", `import "` + modules + `messaging/infrastructure/postgres"`, false},
		{"internal/modules/staff/internal/application", `import "` + modules + `messaging/application/query"`, false},
		{"internal/modules/staff/internal/application", `import "` + modules + `messaging/contract"`, true},
		{"internal/modules/staff/internal/infrastructure/postgres", `import "` + modules + `messaging/wiring/postgres"`, false},
		{"internal/modules/messaging/internal/application", `import "context"`, false},
		{"internal/modules/messaging/application/query/internal/helper", `import "context"`, false},
		{"internal/modules/messaging/application/query", `import "` + modules + `messaging/domain"`, true},
		{"internal/modules/messaging/application/query", `import "` + modules + `messaging/infrastructure/postgres"`, false},
		{"internal/modules/messaging/application/query", "type Position struct { ID string `json:\"id\"` }", false},
		{"internal/modules/messaging", `import "github.com/jackc/pgx/v5"`, false},
		{"internal/modules/messaging/wiring/postgres", `import "` + modules + `messaging"`, true},
		{"internal/modules/messaging/wiring/postgres", `import "github.com/jackc/pgx/v5"`, true},
		{"internal/app", `import "` + modules + `messaging/wiring/postgres"`, true},
		{"internal/app", `import "` + modules + `messaging/infrastructure/postgres"`, false},
		{"internal/modules/identity/internal/application", `import "context"`, false},
		{"internal/modules/identity/application/command/internal/helper", `import "context"`, false},
		{"internal/modules/identity/application/command", "type Session struct { Token string `json:\"token\"` }", false},
		{"internal/modules/identity/application/command", `import "` + modules + `identity/infrastructure/secrets"`, false},
		{"internal/modules/identity", `import "github.com/jackc/pgx/v5/pgxpool"`, false},
		{"internal/modules/identity/wiring/postgres", `import "github.com/jackc/pgx/v5/pgxpool"`, true},
		{"internal/modules/identity/wiring/postgres", `import "` + modules + `identity"`, true},
		{"internal/modules/identity/wiring/postgres", `const q = "SELECT id FROM identity_accounts"`, false},
		{"internal/app", `import "` + modules + `identity/wiring/postgres"`, true},
		{"internal/app", `import "` + modules + `identity/infrastructure/secrets"`, false},
		{"internal/modules/staff/internal/infrastructure/postgres", `import "` + modules + `identity/wiring/postgres"`, false},
		{"internal/modules/deletion/internal/application", `import "` + modules + `identity/contract"`, true},
		{"internal/modules/deletion/internal/infrastructure/postgres", `import "` + modules + `identity/infrastructure/postgres"`, false},
		{"internal/modules/moderation/internal/application", `import "context"`, false},
		{"internal/modules/moderation/application/internal/extra", `import "context"`, false},
		{"internal/modules/moderation/application", `import "` + modules + `moderation/domain"`, true},
		{"internal/modules/moderation/application", `import "` + modules + `moderation/infrastructure/postgres"`, false},
		{"internal/modules/moderation/application", "type Receipt struct { ID string `json:\"id\"` }", false},
		{"internal/modules/moderation", `import "github.com/jackc/pgx/v5/pgxpool"`, false},
		{"internal/modules/moderation/wiring/postgres", `import "github.com/jackc/pgx/v5/pgxpool"`, true},
		{"internal/modules/moderation/wiring/postgres", `import "` + modules + `moderation"`, true},
		{"internal/modules/moderation/wiring/postgres", `const sql = "SELECT id FROM reports"`, false},
		{"internal/app", `import "` + modules + `moderation/wiring/postgres"`, true},
		{"internal/app", `import "` + modules + `moderation/infrastructure/postgres/staff"`, false},
		{"internal/modules/staff/internal/infrastructure/postgres", `import "` + modules + `moderation/contract"`, true},
		{"internal/modules/staff/internal/infrastructure/postgres", `import "` + modules + `moderation/wiring/postgres"`, false},
		{"internal/modules/staff/internal/infrastructure/postgres", `import "` + modules + `moderation/infrastructure/postgres/staff"`, false},
		{"internal/modules/rescue/wiring/postgres", `import "` + modules + `identity/contract"`, true},
		{"internal/modules/rescue/wiring/postgres", `import "` + modules + `identity"`, false},
		{"internal/modules/rescue/wiring/postgres", `import "` + modules + `cases/internal/infrastructure/postgres"`, false},
		{"internal/modules/rescue/wiring/postgres", `const query = "SELECT id FROM cases"`, false},
		{"internal/modules/rescue/application", `import "` + modules + `messaging"`, false},
		{"internal/modules/rescue/application", `import "` + modules + `rescue/wiring/postgres"`, false},
		{"internal/modules/rescue/internal/application", `import "context"`, false},
		{"internal/modules/rescue/contract", `import "github.com/jackc/pgx/v5"`, false},
		{"internal/app", `import "` + modules + `rescue/wiring/postgres"`, true},
		{"internal/modules/cases/application/query", `import "context"`, false},
		{"internal/modules/unknown/internal/domain", `import "context"`, false},
		{"internal/modules/geo", `import "github.com/jackc/pgx/v5/pgxpool"`, false},
		{"internal/modules/geo", `import "` + modules + `geo/wiring/postgres"`, false},
		{"internal/modules/geo/wiring/postgres", `import "` + modules + `geo"`, true},
		{"internal/modules/geo/wiring/postgres", `import "github.com/jackc/pgx/v5/pgxpool"`, true},
		{"internal/modules/geo/wiring/postgres", `import "` + root + `generated/sqlc"`, false},
		{"internal/modules/geo/wiring/postgres", `const query = "SELECT id FROM service_regions"`, false},
		{"internal/modules/publicconfig/wiring/postgres", `import "github.com/jackc/pgx/v5/pgxpool"`, false},
		{"internal/modules/geo/infrastructure/postgres", `import "github.com/jackc/pgx/v5/pgtype"`, true},
		{"internal/modules/geo/infrastructure/cursor", `import "github.com/jackc/pgx/v5/pgtype"`, false},
		{"internal/app", `import "` + modules + `geo/wiring/postgres"`, true},
		{"internal/app", `import "` + modules + `geo/infrastructure/postgres"`, false},
		{"internal/modules/geo/transport/http", `import gin "github.com/gin-gonic/gin"
func Handle(c *gin.Context) {}`, true},
		{"internal/modules/geo", `import gin "github.com/gin-gonic/gin"
func Handle(c *gin.Context) {}`, false},
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "fixture.go", "package fixture\n"+tc.source, 0)
		if err != nil {
			t.Fatal(err)
		}
		if reason := packageViolation(tc.dir, file); (reason == "") != tc.allowed {
			t.Errorf("%s with %s: allowed=%t, violation=%q", tc.dir, tc.source, tc.allowed, reason)
		}
	}
}
