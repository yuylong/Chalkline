package store

// mywork.go：chalkline_list_my_work_items 的存储侧查询（我的工作项聚合）。

import (
	"context"
	"time"
)

// SubmitAuditActions 是「提交过材料」的审计动作集合（audit_logs.action）。
var SubmitAuditActions = []string{
	"workflow.submit_step",
	"workflow.attach_artifact",
	"workflow.update_artifact",
	"workflow.copy_artifact",
}

// ActorWorkSummary 是某操作者在工作项上的审计摘要。
type ActorWorkSummary struct {
	LastActedAt time.Time
	Submitted   bool
}

// ListActorWorkSummaries 批量统计操作者在给定工作项上的最后动作时间与是否提交过材料。
// 无动作的工作项不在返回 map 中。
func ListActorWorkSummaries(ctx context.Context, q Querier, actorID, subjectType string,
	subjectIDs []string) (map[string]ActorWorkSummary, error) {
	out := map[string]ActorWorkSummary{}
	if len(subjectIDs) == 0 {
		return out, nil
	}
	type row struct {
		subjectID string
		summary   ActorWorkSummary
	}
	rows, err := scanAll(ctx, q,
		`SELECT subject_id, max(created_at), bool_or(action = ANY($4::text[]))
		   FROM audit_logs
		  WHERE actor_id = $1 AND subject_type = $2 AND subject_id = ANY($3)
		  GROUP BY subject_id`,
		func(r rowScanner) (row, error) {
			var v row
			err := r.Scan(&v.subjectID, &v.summary.LastActedAt, &v.summary.Submitted)
			return v, err
		}, actorID, subjectType, subjectIDs, SubmitAuditActions)
	if err != nil {
		return nil, err
	}
	for _, it := range rows {
		out[it.subjectID] = it.summary
	}
	return out, nil
}

// ListReviewedSubjects 批量取某评审人评审过的工作项及最近评审时间（当前轮 + 历史轮）。
func ListReviewedSubjects(ctx context.Context, q Querier, reviewerID, subjectType string,
	subjectIDs []string) (map[string]time.Time, error) {
	out := map[string]time.Time{}
	if len(subjectIDs) == 0 {
		return out, nil
	}
	type row struct {
		subjectID string
		at        time.Time
	}
	rows, err := scanAll(ctx, q,
		`SELECT work_item_id, max(at) FROM (
		   SELECT wi.work_item_id, g.created_at AS at
		     FROM gate_approvals g
		     JOIN workflow_instances wi ON wi.id = g.instance_id
		    WHERE g.reviewer_id = $1 AND wi.work_item_type = $2 AND wi.work_item_id = ANY($3)
		   UNION ALL
		   SELECT wi.work_item_id, h.created_at AS at
		     FROM approval_history h
		     JOIN workflow_instances wi ON wi.id = h.instance_id
		    WHERE h.reviewer_id = $1 AND wi.work_item_type = $2 AND wi.work_item_id = ANY($3)
		 ) x GROUP BY work_item_id`,
		func(r rowScanner) (row, error) {
			var v row
			err := r.Scan(&v.subjectID, &v.at)
			return v, err
		}, reviewerID, subjectType, subjectIDs)
	if err != nil {
		return nil, err
	}
	for _, it := range rows {
		out[it.subjectID] = it.at
	}
	return out, nil
}
