package store

import (
	"context"
)

// deviceWorkspaces maps each of ids that names a device of orgID to its
// workspace ("" for none); ids of no such device are absent.
func (s *Store) deviceWorkspaces(ctx context.Context, orgID string, ids []string) (map[string]string, error) {
	out := map[string]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.db.Query(ctx,
		`SELECT id, COALESCE(workspace_id, '') FROM devices WHERE org_id = $1 AND id = ANY($2::text[])`,
		orgID, dedupe(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, ws string
		if err := rows.Scan(&id, &ws); err != nil {
			return nil, err
		}
		out[id] = ws
	}
	return out, rows.Err()
}

func dedupe(ids []string) []string {
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
