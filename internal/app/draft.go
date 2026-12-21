package app

// draft.go：节点材料暂存（草稿）用例（docs/domain/workflow.md「材料暂存」）。
//
// 文档可能很长，一次写不完：允许在节点上先存草稿、反复修改，想好后再正式提交。
// 草稿是「人的写作台」，不是材料：
//   - 按人私有：同 (实例, 节点, 类型) 每人一份，互不覆盖（多人写同一节点不互相踩）；
//   - 不参与门禁判定，不出现在成果物列表与评审视图；
//   - 正式提交（submit_step / attach_artifact）成功后，本人同类型草稿在提交事务内清除。
// 因此「多人在同一节点提交文档」的最终结果仍由 artifacts 的唯一键裁决：
// 单份类型同类型在本轮内只有最后提交的一份生效（轮内覆盖、不归档旧版）；
// 评审结论产生时本轮单份文档才封存到 artifact_versions（历史轮次）；台账型按条追加、round_no=0。

import (
	"context"
	"strings"
	"time"

	"github.com/yuylong/Chalkline/internal/domain/workitem"
	"github.com/yuylong/Chalkline/internal/store"
)

// ArtifactDraftInput 是草稿入参（整条材料：类型 / 来源 / 标题 / 外链 / 正文）。
// 与正式提交不同，草稿允许字段不全（正文写一半、外链待补）——校验只要求
// 类型与来源是已定义取值，不变量 14 的 kind↔provider 匹配留到正式提交时判定。
type ArtifactDraftInput struct {
	Kind       string `json:"kind"`
	Provider   string `json:"provider"`
	URL        string `json:"url,omitempty"`
	ExternalID string `json:"externalId,omitempty"`
	Title      string `json:"title,omitempty"`
	Summary    string `json:"summary,omitempty"`
	Content    string `json:"content,omitempty"`
}

// ArtifactDraftView 是草稿投影（只回本人草稿）。
type ArtifactDraftView struct {
	NodeID     string `json:"nodeId"`
	Kind       string `json:"kind"`
	Provider   string `json:"provider"`
	URL        string `json:"url,omitempty"`
	ExternalID string `json:"externalId,omitempty"`
	Title      string `json:"title,omitempty"`
	Summary    string `json:"summary,omitempty"`
	Content    string `json:"content,omitempty"`
	UpdatedAt  string `json:"updatedAt"`
}

// artifactDraftViewOf 把草稿行投影为视图（纯函数，可单测）。
func artifactDraftViewOf(d store.ArtifactDraftRow) ArtifactDraftView {
	v := ArtifactDraftView{
		NodeID: d.NodeID, Kind: d.Kind, Provider: d.Provider,
		URL: d.URL, ExternalID: d.ExternalID, Title: d.Title, Summary: d.Summary, Content: d.Content,
	}
	if !d.UpdatedAt.IsZero() {
		v.UpdatedAt = d.UpdatedAt.UTC().Format(time.RFC3339)
	}
	return v
}

// normalizeDraft 归一化并校验草稿入参（纯函数，可单测）。
// 与正式提交不同，这里只要求类型与来源是已定义取值：
//   - 不变量 14 的 kind↔provider 匹配留到正式提交时判定（草稿可能原地改主意）；
//   - 正文写一半可以，但整条草稿至少要有一项非空内容；
//   - 外部 provider 的正文留在外部系统，草稿只留定位信息（与 summarizeRef 同源）。
func normalizeDraft(in ArtifactDraftInput) (ArtifactDraftInput, error) {
	return normalizeDraftWith(in, nil)
}

// normalizeDraftWith 在 normalizeDraft 基础上按给定类型目录校验（服务层传入库内注册表）。
func normalizeDraftWith(in ArtifactDraftInput, cat workitem.KindCatalog) (ArtifactDraftInput, error) {
	in.Kind = strings.TrimSpace(in.Kind)
	in.Provider = strings.TrimSpace(in.Provider)
	in.Title = strings.TrimSpace(in.Title)
	in.URL = strings.TrimSpace(in.URL)
	in.ExternalID = strings.TrimSpace(in.ExternalID)
	if cat == nil {
		cat = workitem.BuiltinKindCatalog()
	}
	if !cat.Valid(workitem.ArtifactKind(in.Kind)) {
		return in, Invalid("材料类型 %q 未定义", in.Kind)
	}
	if !workitem.ArtifactProvider(in.Provider).Valid() {
		return in, Invalid("provider %q 未定义", in.Provider)
	}
	if in.Provider != string(workitem.ProviderInline) {
		in.Content = ""
	}
	summary, err := normalizeArtifactSummary(in.Summary)
	if err != nil {
		return in, err
	}
	in.Summary = summary
	if in.Title == "" && in.URL == "" && in.ExternalID == "" && in.Summary == "" &&
		strings.TrimSpace(in.Content) == "" {
		return in, Invalid("草稿内容为空：标题、摘要、外链与正文至少要填一项")
	}
	return in, nil
}

// SaveArtifactDraft 暂存草稿（同人同节点同类型覆盖）。权限与提交材料一致：
// 能提交该节点的人才能存草稿；节点状态不限——文档可以在阶段开始前就动笔。
func (s *Service) SaveArtifactDraft(ctx context.Context, actor Actor, wtype workitem.Scope,
	workItemID, nodeID string, in ArtifactDraftInput) (ArtifactDraftView, error) {
	var (
		view ArtifactDraftView
		kind string
	)
	err := s.DB.WithTx(ctx, func(q store.Querier) error {
		if _, _, err := s.stepPermission(ctx, q, actor, wtype, workItemID); err != nil {
			return err
		}
		cat, err := s.kindCatalog(ctx, q)
		if err != nil {
			return err
		}
		in, err := normalizeDraftWith(in, cat)
		if err != nil {
			return err
		}
		kind = in.Kind
		row, err := store.InstanceByWorkItem(ctx, q, wtype, workItemID)
		if err != nil {
			return wrapNotFound(err, "工作流实例不存在")
		}
		updatedAt, err := store.UpsertArtifactDraft(ctx, q, store.ArtifactDraftRow{
			ID: s.newID("artd"), InstanceID: row.ID, NodeID: nodeID, Kind: kind,
			Provider: in.Provider, URL: in.URL, ExternalID: in.ExternalID,
			Title: in.Title, Summary: in.Summary, Content: in.Content, CreatedBy: actor.UserID,
		})
		if err != nil {
			return err
		}
		view = artifactDraftViewOf(store.ArtifactDraftRow{
			NodeID: nodeID, Kind: kind, Provider: in.Provider,
			URL: in.URL, ExternalID: in.ExternalID, Title: in.Title, Summary: in.Summary,
			Content: in.Content, UpdatedAt: updatedAt,
		})
		return audit(ctx, q, actor, "artifact.save_draft", string(wtype), workItemID,
			map[string]any{"node": nodeID, "kind": kind, "bytes": len(in.Content)})
	})
	return view, err
}

// ListArtifactDrafts 列出本人该工作项下的全部草稿（他人草稿不可见）。
func (s *Service) ListArtifactDrafts(ctx context.Context, actor Actor, wtype workitem.Scope,
	workItemID string) ([]ArtifactDraftView, error) {
	q := s.DB.Q()
	if _, _, err := s.stepPermission(ctx, q, actor, wtype, workItemID); err != nil {
		return nil, err
	}
	row, err := store.InstanceByWorkItem(ctx, q, wtype, workItemID)
	if err != nil {
		return nil, wrapNotFound(err, "工作流实例不存在")
	}
	rows, err := store.ListArtifactDrafts(ctx, q, row.ID, actor.UserID)
	if err != nil {
		return nil, err
	}
	out := make([]ArtifactDraftView, 0, len(rows))
	for _, d := range rows {
		out = append(out, artifactDraftViewOf(d))
	}
	return out, nil
}

// DeleteArtifactDraft 删除本人草稿（幂等：没有记录也返回成功）。
func (s *Service) DeleteArtifactDraft(ctx context.Context, actor Actor, wtype workitem.Scope,
	workItemID, nodeID, kind string) error {
	return s.DB.WithTx(ctx, func(q store.Querier) error {
		if _, _, err := s.stepPermission(ctx, q, actor, wtype, workItemID); err != nil {
			return err
		}
		row, err := store.InstanceByWorkItem(ctx, q, wtype, workItemID)
		if err != nil {
			return wrapNotFound(err, "工作流实例不存在")
		}
		if err := store.DeleteArtifactDraft(ctx, q, row.ID, nodeID, kind, actor.UserID); err != nil {
			return err
		}
		return audit(ctx, q, actor, "artifact.delete_draft", string(wtype), workItemID,
			map[string]any{"node": nodeID, "kind": kind})
	})
}
