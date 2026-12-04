// Package audit writes append-only audit records. There is intentionally
// no UPDATE or DELETE path for admin_audit_logs anywhere in this codebase.
package audit

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Write inserts one audit row. A failure to write the audit log is returned
// to the caller; handlers for mutating endpoints treat it as an error so a
// privileged action is never silently un-audited. If the audit table does
// not exist yet (migrations not applied), the insert fails and the caller
// decides; reads must never depend on this package.
func Write(ctx context.Context, pool *pgxpool.Pool, adminID, action, resourceType, resourceID string, details any, ip string) error {
	var detailsJSON []byte
	if details != nil {
		b, err := json.Marshal(details)
		if err != nil {
			return err
		}
		detailsJSON = b
	} else {
		detailsJSON = []byte("{}")
	}
	_, err := pool.Exec(ctx,
		`INSERT INTO admin_audit_logs (admin_id, action, resource_type, resource_id, details, ip_address)
		 VALUES ($1, $2, $3, $4, $5::jsonb, $6)`,
		nullableUUID(adminID), action, resourceType, nullableStr(resourceID), detailsJSON, ip)
	return err
}

func nullableUUID(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullableStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}
