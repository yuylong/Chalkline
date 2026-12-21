package store

// member.go：迭代与任务级人员设置（docs/domain/model.md「Iteration 成员」「Task 成员」）。
// 成员归属以产品成员为前提；两张表随所属迭代/任务外键级联清理。

import (
	"context"
	"time"
)

// IterationMemberRow 是迭代成员存储形态（联了用户展示名）。
type IterationMemberRow struct {
	IterationID string
	UserID      string
	Username    string
	DisplayName string
	Role        string
	CreatedBy   string
	CreatedAt   time.Time
}

// TaskMemberRow 是任务成员存储形态（联了用户展示名）。
type TaskMemberRow struct {
	TaskID      string
	UserID      string
	Username    string
	DisplayName string
	Role        string
	CreatedBy   string
	CreatedAt   time.Time
}

// ListIterationMembers 列迭代成员（含用户展示名）。
func ListIterationMembers(ctx context.Context, q Querier, iterationID string) ([]IterationMemberRow, error) {
	return scanAll(ctx, q,
		`SELECT m.iteration_id, m.user_id, u.username, u.display_name, m.role, m.created_by, m.created_at
		 FROM iteration_members m JOIN users u ON u.id = m.user_id
		 WHERE m.iteration_id = $1 ORDER BY m.created_at, m.user_id`,
		func(row rowScanner) (IterationMemberRow, error) {
			var m IterationMemberRow
			err := row.Scan(&m.IterationID, &m.UserID, &m.Username, &m.DisplayName,
				&m.Role, &m.CreatedBy, &m.CreatedAt)
			return m, err
		}, iterationID)
}

// IterationMemberRoleOf 查某人在迭代中的角色；非成员 ok=false。
func IterationMemberRoleOf(ctx context.Context, q Querier, iterationID, userID string) (string, bool, error) {
	var role string
	err := q.QueryRow(ctx,
		`SELECT role FROM iteration_members WHERE iteration_id = $1 AND user_id = $2`,
		iterationID, userID).Scan(&role)
	if err == ErrNotFound {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return role, true, nil
}

// ListIterationMemberUserIDs 列迭代成员 id（可按角色过滤；roles 空 = 全部）。
func ListIterationMemberUserIDs(ctx context.Context, q Querier, iterationID string, roles []string) ([]string, error) {
	if len(roles) == 0 {
		return scanAll(ctx, q,
			`SELECT m.user_id FROM iteration_members m JOIN users u ON u.id = m.user_id
			 WHERE m.iteration_id = $1 AND u.status = 'active' ORDER BY m.user_id`,
			scanString, iterationID)
	}
	return scanAll(ctx, q,
		`SELECT m.user_id FROM iteration_members m JOIN users u ON u.id = m.user_id
		 WHERE m.iteration_id = $1 AND m.role = ANY($2) AND u.status = 'active' ORDER BY m.user_id`,
		scanString, iterationID, roles)
}

// ListIterationMemberUserIDsByIterations 批量列多个迭代的成员 id（通知解析用）。
func ListIterationMemberUserIDsByIterations(ctx context.Context, q Querier, iterationIDs []string) ([]string, error) {
	if len(iterationIDs) == 0 {
		return nil, nil
	}
	return scanAll(ctx, q,
		`SELECT DISTINCT m.user_id FROM iteration_members m JOIN users u ON u.id = m.user_id
		 WHERE m.iteration_id = ANY($1) AND u.status = 'active' ORDER BY m.user_id`,
		scanString, iterationIDs)
}

// UpsertIterationMember 加入或调整迭代成员角色。
func UpsertIterationMember(ctx context.Context, q Querier, iterationID, userID, role, createdBy string) error {
	_, err := q.Exec(ctx,
		`INSERT INTO iteration_members (iteration_id, user_id, role, created_by)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (iteration_id, user_id) DO UPDATE SET role = EXCLUDED.role`,
		iterationID, userID, role, createdBy)
	return err
}

// RemoveIterationMember 移除迭代成员。
func RemoveIterationMember(ctx context.Context, q Querier, iterationID, userID string) error {
	tag, err := q.Exec(ctx,
		`DELETE FROM iteration_members WHERE iteration_id = $1 AND user_id = $2`,
		iterationID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// MemberAssignmentRow 是整组替换成员时的入参行（user_id + role）。
type MemberAssignmentRow struct {
	UserID string
	Role   string
}

// ReplaceIterationMembers 整组替换迭代成员（调用方已校验角色与至少一位 PM）。
// 先删后插，保留新列表中的 created_by 语义为本次操作者。
func ReplaceIterationMembers(ctx context.Context, q Querier, iterationID string,
	members []MemberAssignmentRow, createdBy string) error {
	if _, err := q.Exec(ctx, `DELETE FROM iteration_members WHERE iteration_id = $1`, iterationID); err != nil {
		return err
	}
	for _, m := range members {
		if _, err := q.Exec(ctx,
			`INSERT INTO iteration_members (iteration_id, user_id, role, created_by)
			 VALUES ($1, $2, $3, $4)`,
			iterationID, m.UserID, m.Role, createdBy); err != nil {
			return err
		}
	}
	return nil
}

// ListTaskMembers 列任务成员（含用户展示名）。
func ListTaskMembers(ctx context.Context, q Querier, taskID string) ([]TaskMemberRow, error) {
	return scanAll(ctx, q,
		`SELECT m.task_id, m.user_id, u.username, u.display_name, m.role, m.created_by, m.created_at
		 FROM task_members m JOIN users u ON u.id = m.user_id
		 WHERE m.task_id = $1 ORDER BY m.created_at, m.user_id`,
		func(row rowScanner) (TaskMemberRow, error) {
			var m TaskMemberRow
			err := row.Scan(&m.TaskID, &m.UserID, &m.Username, &m.DisplayName,
				&m.Role, &m.CreatedBy, &m.CreatedAt)
			return m, err
		}, taskID)
}

// TaskMemberRoleOf 查某人在任务中的角色；非成员 ok=false。
func TaskMemberRoleOf(ctx context.Context, q Querier, taskID, userID string) (string, bool, error) {
	var role string
	err := q.QueryRow(ctx,
		`SELECT role FROM task_members WHERE task_id = $1 AND user_id = $2`,
		taskID, userID).Scan(&role)
	if err == ErrNotFound {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return role, true, nil
}

// ListTaskMemberUserIDs 列任务成员 id（可按角色过滤；roles 空 = 全部）。
func ListTaskMemberUserIDs(ctx context.Context, q Querier, taskID string, roles []string) ([]string, error) {
	if len(roles) == 0 {
		return scanAll(ctx, q,
			`SELECT m.user_id FROM task_members m JOIN users u ON u.id = m.user_id
			 WHERE m.task_id = $1 AND u.status = 'active' ORDER BY m.user_id`,
			scanString, taskID)
	}
	return scanAll(ctx, q,
		`SELECT m.user_id FROM task_members m JOIN users u ON u.id = m.user_id
		 WHERE m.task_id = $1 AND m.role = ANY($2) AND u.status = 'active' ORDER BY m.user_id`,
		scanString, taskID, roles)
}

// ListTaskMemberUserIDsByProducts 批量列多个产品的任务成员 id（用于任务列表视图批量补充成员）。
func ListTaskMemberUserIDsByProducts(ctx context.Context, q Querier, productIDs []string) ([]string, error) {
	if len(productIDs) == 0 {
		return nil, nil
	}
	return scanAll(ctx, q,
		`SELECT DISTINCT m.user_id FROM task_members m
		 JOIN tasks t ON t.id = m.task_id
		 WHERE t.product_id = ANY($1) ORDER BY m.user_id`,
		scanString, productIDs)
}

// UpsertTaskMember 加入或调整任务成员角色。
func UpsertTaskMember(ctx context.Context, q Querier, taskID, userID, role, createdBy string) error {
	_, err := q.Exec(ctx,
		`INSERT INTO task_members (task_id, user_id, role, created_by)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (task_id, user_id) DO UPDATE SET role = EXCLUDED.role`,
		taskID, userID, role, createdBy)
	return err
}

// RemoveTaskMember 移除任务成员。
func RemoveTaskMember(ctx context.Context, q Querier, taskID, userID string) error {
	tag, err := q.Exec(ctx, `DELETE FROM task_members WHERE task_id = $1 AND user_id = $2`, taskID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ReplaceTaskMembers 整组替换任务成员（调用方已校验角色）。
func ReplaceTaskMembers(ctx context.Context, q Querier, taskID string,
	members []MemberAssignmentRow, createdBy string) error {
	if _, err := q.Exec(ctx, `DELETE FROM task_members WHERE task_id = $1`, taskID); err != nil {
		return err
	}
	for _, m := range members {
		if _, err := q.Exec(ctx,
			`INSERT INTO task_members (task_id, user_id, role, created_by)
			 VALUES ($1, $2, $3, $4)`,
			taskID, m.UserID, m.Role, createdBy); err != nil {
			return err
		}
	}
	return nil
}
