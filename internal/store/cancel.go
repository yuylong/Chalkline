package store

// cancel.go：任务中止请求与审批留痕（docs/domain/model.md「任务中止」）。
// 中止是两步流程：负责人发起请求（理由必填）→ 产品 owner / pm / admin 审批；
// 审批通过才经引擎 Instance.Cancel 置位（红线 1），请求与决策全量留痕。

import (
	"context"
	"time"
)

// TaskCancelRequestRow 是中止请求存储形态。
type TaskCancelRequestRow struct {
	ID          string
	TaskID      string
	Reason      string
	RequestedBy string
	Status      string // pending / approved / rejected
	DecidedBy   string
	Comment     string
	DecidedAt   *time.Time
	CreatedAt   time.Time
}

const cancelRequestCols = `id, task_id, reason, requested_by, status, decided_by, comment, decided_at, created_at`

func scanCancelRequest(row rowScanner) (TaskCancelRequestRow, error) {
	var r TaskCancelRequestRow
	err := row.Scan(&r.ID, &r.TaskID, &r.Reason, &r.RequestedBy, &r.Status,
		&r.DecidedBy, &r.Comment, &r.DecidedAt, &r.CreatedAt)
	return r, err
}

// InsertCancelRequest 写入中止请求。
func InsertCancelRequest(ctx context.Context, q Querier, r TaskCancelRequestRow) error {
	_, err := q.Exec(ctx,
		`INSERT INTO task_cancel_requests (id, task_id, reason, requested_by)
		 VALUES ($1, $2, $3, $4)`,
		r.ID, r.TaskID, r.Reason, r.RequestedBy)
	return err
}

// PendingCancelRequestByTask 取任务的待审批中止请求；无待决请求返回 ErrNotFound。
func PendingCancelRequestByTask(ctx context.Context, q Querier, taskID string) (TaskCancelRequestRow, error) {
	return scanCancelRequest(q.QueryRow(ctx,
		`SELECT `+cancelRequestCols+` FROM task_cancel_requests
		 WHERE task_id = $1 AND status = 'pending' ORDER BY created_at DESC LIMIT 1`, taskID))
}

// LatestCancelRequestByTask 取任务最近一条中止请求（含已决策的，任务详情展示用）。
func LatestCancelRequestByTask(ctx context.Context, q Querier, taskID string) (TaskCancelRequestRow, error) {
	return scanCancelRequest(q.QueryRow(ctx,
		`SELECT `+cancelRequestCols+` FROM task_cancel_requests
		 WHERE task_id = $1 ORDER BY created_at DESC LIMIT 1`, taskID))
}

// DecideCancelRequest 决策中止请求（approve 时 comment 可空，reject 必填由 app 层校验）。
func DecideCancelRequest(ctx context.Context, q Querier, id, status, decidedBy, comment string, at time.Time) error {
	tag, err := q.Exec(ctx,
		`UPDATE task_cancel_requests
		 SET status = $2, decided_by = $3, comment = $4, decided_at = $5
		 WHERE id = $1 AND status = 'pending'`,
		id, status, decidedBy, comment, at)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
