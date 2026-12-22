package system

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"gorm.io/gorm"
	"zelior/internal/auth"
	"zelior/internal/core/cache"
)

var ErrWorkspaceStats = errors.New("invalid workspace statistics selection")

const statsNamespace = "workspace"

var countSources = map[string]string{
	"users":       "sys_user",
	"roles":       "sys_role",
	"attachments": "site_attachment WHERE NOT is_avatar AND NOT s3_detached",
	"logs":        "sys_operation_log",
}

type WorkspaceStats map[string]int64

func (u Users) WorkspaceStats(ctx context.Context, actor auth.Account, widgets string) (WorkspaceStats, error) {
	names := []string{"users", "roles", "attachments", "logs"}
	if widgets != "" {
		names = strings.SplitN(widgets, ",", len(countSources)+1)
		seen := map[string]bool{}
		for _, name := range names {
			if countSources[name] == "" || seen[name] {
				return nil, ErrWorkspaceStats
			}
			seen[name] = true
		}
	}
	snapshot := u.Stats.ReadCounts(ctx, statsNamespace, names)
	totals := WorkspaceStats{}
	err := u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		access, err := authorizeWorkspace(tx, actor)
		if err != nil {
			return err
		}
		var missing, queries []string
		for _, name := range names {
			if !access[name] {
				continue
			}
			if n, ok := snapshot.Get(name); ok {
				totals[name] = n
				continue
			}
			// Only fixed server-side expressions can enter this query.
			missing = append(missing, name)
			queries = append(queries, "(SELECT count(*) FROM "+countSources[name]+")")
		}
		if len(missing) == 0 {
			return nil
		}
		values := make([]int64, len(missing))
		args := make([]any, len(missing))
		for i := range values {
			args[i] = &values[i]
		}
		if err := tx.Raw("SELECT " + strings.Join(queries, ",")).Row().Scan(args...); err != nil {
			return err
		}
		for i, name := range missing {
			totals[name] = values[i]
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	snapshot.Publish(ctx, totals)
	return totals, nil
}

// Called once per completed write, including batches. Failed writes can
// still add a failure audit, but never change entity totals.
func InvalidateWorkspaceStats(ctx context.Context, b cache.Backend, operation string, success bool) {
	names := []string{"logs"}
	if success {
		switch operation {
		case UserCreate, UserDelete, "account:register":
			names = append(names, "users")
		case RoleCreate, RoleDelete:
			names = append(names, "roles")
		case AttachmentUpload, PersonalUpload, AttachmentDelete, AttachmentDetach, S3Associate, AttachmentGroupManage:
			names = append(names, "attachments")
		}
	}
	b.InvalidateCounts(ctx, statsNamespace, names...)
}
