package app

// artifactkind.go：材料类型注册表用例（docs/domain/model.md Artifact）。
//
// 内置类型由迁移 seed，自定义类型由 admin 维护。类型定义决定不变量 14 的允许来源
// 与单份/台账语义（multi）。删除是严格语义：内置不可删；被任何工作流模板引用，
// 或存在存量材料 / 历史版本 / 草稿引用时都不可删，只能归档（archived）。

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yuylong/Chalkline/internal/domain/identity"
	"github.com/yuylong/Chalkline/internal/domain/workitem"
	"github.com/yuylong/Chalkline/internal/store"
)

// ArtifactKindView 是材料类型视图。
type ArtifactKindView struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Description string   `json:"description,omitempty"`
	Providers   []string `json:"providers"`
	Multi       bool     `json:"multi"`
	Builtin     bool     `json:"builtin"`
	Archived    bool     `json:"archived"`
	UpdatedAt   string   `json:"updatedAt,omitempty"`
}

// ArtifactKindInput 是新建类型入参。
type ArtifactKindInput struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Description string   `json:"description,omitempty"`
	Providers   []string `json:"providers"`
	// Multi 台账型：同节点可多份。创建后不可改（数据语义随存量材料固化）。
	Multi bool `json:"multi"`
}

// ArtifactKindUpdateInput 是更新入参（nil 即不改；key / multi 不可改）。
type ArtifactKindUpdateInput struct {
	Label       *string   `json:"label,omitempty"`
	Description *string   `json:"description,omitempty"`
	Providers   *[]string `json:"providers,omitempty"`
	Archived    *bool     `json:"archived,omitempty"`
}

// ArtifactKindExists 表示 key 已被占用。
func ArtifactKindExists(key string) *Error {
	return &Error{Status: 409, Code: "ARTIFACT_KIND_EXISTS",
		Message: fmt.Sprintf("材料类型 %q 已存在", key)}
}

// ArtifactKindBuiltin 表示内置类型不允许删除。
func ArtifactKindBuiltin(key string) *Error {
	return &Error{Status: 409, Code: "ARTIFACT_KIND_BUILTIN",
		Message: fmt.Sprintf("材料类型 %q 是内置类型，不允许删除（可归档停用）", key)}
}

// ArtifactKindInUse 表示类型仍被引用，不允许删除 / 归档。
func ArtifactKindInUse(key, action string, details map[string]any) *Error {
	return &Error{Status: 409, Code: "ARTIFACT_KIND_IN_USE",
		Message: fmt.Sprintf("材料类型 %q 仍被引用，不允许%s；请先解除引用或改为归档", key, action),
		Details: details}
}

// artifactKindKeyPattern 与迁移里的 CHECK 约束保持一致，另加 2 字符下限。
var artifactKindKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,49}$`)

// artifactKindViewOf 把行投影为视图。
func artifactKindViewOf(r store.ArtifactKindRow) ArtifactKindView {
	v := ArtifactKindView{
		Key: r.Key, Label: r.Label, Description: r.Description, Providers: r.Providers,
		Multi: r.Multi, Builtin: r.Builtin, Archived: r.Archived,
	}
	if !r.UpdatedAt.IsZero() {
		v.UpdatedAt = r.UpdatedAt.UTC().Format(time.RFC3339)
	}
	return v
}

// ListArtifactKinds 列材料类型：成员看未归档；pm / admin 可带 includeArchived 看全部（维护归档项需要）。
func (s *Service) ListArtifactKinds(ctx context.Context, actor Actor, includeArchived bool) ([]ArtifactKindView, error) {
	if includeArchived && !actor.Roles.HasAny(identity.RolePM) {
		includeArchived = false
	}
	rows, err := store.ListArtifactKinds(ctx, s.DB.Q(), includeArchived)
	if err != nil {
		return nil, err
	}
	out := make([]ArtifactKindView, 0, len(rows))
	for _, r := range rows {
		out = append(out, artifactKindViewOf(r))
	}
	return out, nil
}

// kindCatalog 加载生效的类型目录（含归档，内置兜底合并）。
// 材料校验与模板保存都从这里取，避免领域层硬编码自定义类型。
func (s *Service) kindCatalog(ctx context.Context, q store.Querier) (workitem.KindCatalog, error) {
	rows, err := store.ListArtifactKinds(ctx, q, true)
	if err != nil {
		return nil, err
	}
	cat := workitem.BuiltinKindCatalog()
	for _, r := range rows {
		providers := make([]workitem.ArtifactProvider, 0, len(r.Providers))
		for _, p := range r.Providers {
			providers = append(providers, workitem.ArtifactProvider(p))
		}
		cat[workitem.ArtifactKind(r.Key)] = workitem.ArtifactKindSpec{
			Key: workitem.ArtifactKind(r.Key), Label: r.Label, Description: r.Description,
			Providers: providers, Multi: r.Multi, Builtin: r.Builtin, Archived: r.Archived,
		}
	}
	return cat, nil
}

// materialProviders 返回材料类型允许声明的来源（redmine 仅用于流程记录，不承载材料）。
func materialProviders() []workitem.ArtifactProvider {
	return []workitem.ArtifactProvider{
		workitem.ProviderGit, workitem.ProviderSVN, workitem.ProviderOutline,
		workitem.ProviderFile, workitem.ProviderURL, workitem.ProviderInline,
	}
}

// normalizeKindProviders 去空白、去重并校验来源合法。
func normalizeKindProviders(in []string) ([]string, error) {
	if len(in) == 0 {
		return nil, Invalid("至少选择一个允许来源")
	}
	allowed := map[workitem.ArtifactProvider]bool{}
	for _, p := range materialProviders() {
		allowed[p] = true
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, raw := range in {
		p := strings.TrimSpace(raw)
		if p == "" || seen[p] {
			continue
		}
		if !allowed[workitem.ArtifactProvider(p)] {
			return nil, Invalid("未知材料来源 %q（可选：git / svn / outline / file / url / inline）", p)
		}
		seen[p] = true
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil, Invalid("至少选择一个允许来源")
	}
	return out, nil
}

// normalizeKindLabel 去空白并校验展示名。
func normalizeKindLabel(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", Invalid("材料类型名称不可为空")
	}
	if utf8.RuneCountInString(s) > 40 {
		return "", Invalid("材料类型名称最多 40 字")
	}
	return s, nil
}

// CreateArtifactKind 新建自定义类型（pm / admin，写审计）。
// 材料类型是工作流模板的词汇表，写权限与模板保持一致，否则 PM 改模板时会卡在未知类型上。
func (s *Service) CreateArtifactKind(ctx context.Context, actor Actor, in ArtifactKindInput) (ArtifactKindView, error) {
	if err := requirePM(actor, "维护材料类型"); err != nil {
		return ArtifactKindView{}, err
	}
	key := strings.TrimSpace(in.Key)
	if !artifactKindKeyPattern.MatchString(key) {
		return ArtifactKindView{}, Invalid("key 需为小写字母开头的 snake_case（2–50 位，仅 a-z0-9_）")
	}
	label, err := normalizeKindLabel(in.Label)
	if err != nil {
		return ArtifactKindView{}, err
	}
	providers, err := normalizeKindProviders(in.Providers)
	if err != nil {
		return ArtifactKindView{}, err
	}
	var out ArtifactKindView
	err = s.DB.WithTx(ctx, func(q store.Querier) error {
		if _, err := store.ArtifactKindByKey(ctx, q, key); err == nil {
			return ArtifactKindExists(key)
		} else if !errors.Is(err, store.ErrNotFound) {
			return err
		}
		if err := store.InsertArtifactKind(ctx, q, store.ArtifactKindRow{
			Key: key, Label: label, Description: strings.TrimSpace(in.Description),
			Providers: providers, Multi: in.Multi,
		}); err != nil {
			if store.IsDuplicate(err) {
				return ArtifactKindExists(key)
			}
			return err
		}
		row, err := store.ArtifactKindByKey(ctx, q, key)
		if err != nil {
			return err
		}
		out = artifactKindViewOf(row)
		return audit(ctx, q, actor, "artifact_kind.create", "artifact_kind", key,
			map[string]any{"label": label, "providers": providers, "multi": in.Multi})
	})
	return out, err
}

// UpdateArtifactKind 更新类型（pm / admin，写审计）。
// 内置类型只允许改展示名 / 描述 / 归档，不允许改允许来源；multi 始终不可改。
func (s *Service) UpdateArtifactKind(ctx context.Context, actor Actor, key string,
	in ArtifactKindUpdateInput) (ArtifactKindView, error) {
	if err := requirePM(actor, "维护材料类型"); err != nil {
		return ArtifactKindView{}, err
	}
	var out ArtifactKindView
	err := s.DB.WithTx(ctx, func(q store.Querier) error {
		row, err := store.ArtifactKindByKey(ctx, q, key)
		if err != nil {
			return wrapNotFound(err, "材料类型不存在")
		}
		var upd store.ArtifactKindUpdate
		if in.Label != nil {
			label, err := normalizeKindLabel(*in.Label)
			if err != nil {
				return err
			}
			upd.Label = &label
		}
		if in.Description != nil {
			desc := strings.TrimSpace(*in.Description)
			upd.Description = &desc
		}
		if in.Providers != nil {
			if row.Builtin {
				return Invalid("内置类型的允许来源不可修改")
			}
			providers, err := normalizeKindProviders(*in.Providers)
			if err != nil {
				return err
			}
			upd.Providers = &providers
		}
		if in.Archived != nil {
			// 归档 = 从新建下拉框下架。仍被活跃模板引用时拒绝：否则必填门禁将无法选材。
			if *in.Archived && !row.Archived {
				refs, err := store.ArtifactKindWorkflowRefs(ctx, q, key, true)
				if err != nil {
					return err
				}
				if len(refs) > 0 {
					return ArtifactKindInUse(key, "归档", artifactKindRefDetails(refs, store.ArtifactKindMaterialCounts{}))
				}
			}
			upd.Archived = in.Archived
		}
		if err := store.UpdateArtifactKind(ctx, q, key, upd); err != nil {
			return wrapNotFound(err, "材料类型不存在")
		}
		updated, err := store.ArtifactKindByKey(ctx, q, key)
		if err != nil {
			return err
		}
		out = artifactKindViewOf(updated)
		return audit(ctx, q, actor, "artifact_kind.update", "artifact_kind", key,
			map[string]any{"label": updated.Label, "providers": updated.Providers,
				"archived": updated.Archived})
	})
	return out, err
}

// DeleteArtifactKind 删除类型（admin）：严格守卫，只能删「从未被引用」的自定义类型。
func (s *Service) DeleteArtifactKind(ctx context.Context, actor Actor, key string) error {
	if !actor.IsAdmin {
		return RoleRequiredFor(actor, "admin", "材料类型删除需要 admin 角色")
	}
	return s.DB.WithTx(ctx, func(q store.Querier) error {
		row, err := store.ArtifactKindByKey(ctx, q, key)
		if err != nil {
			return wrapNotFound(err, "材料类型不存在")
		}
		if row.Builtin {
			return ArtifactKindBuiltin(key)
		}
		// 严格口径：任何模板（含已归档模板）与任何存量材料 / 历史版本 / 草稿都算引用。
		refs, err := store.ArtifactKindWorkflowRefs(ctx, q, key, false)
		if err != nil {
			return err
		}
		counts, err := store.CountArtifactKindRefs(ctx, q, key)
		if err != nil {
			return err
		}
		if len(refs) > 0 || counts.Materials > 0 || counts.Versions > 0 || counts.Drafts > 0 {
			return ArtifactKindInUse(key, "删除", artifactKindRefDetails(refs, counts))
		}
		if err := store.DeleteArtifactKind(ctx, q, key); err != nil {
			return wrapNotFound(err, "材料类型不存在")
		}
		return audit(ctx, q, actor, "artifact_kind.delete", "artifact_kind", key,
			map[string]any{"label": row.Label})
	})
}

// artifactKindRefDetails 组装 409 明细：哪些模板与多少存量引用挡住了操作。
func artifactKindRefDetails(refs []store.ArtifactKindWorkflowRef, counts store.ArtifactKindMaterialCounts) map[string]any {
	workflows := make([]map[string]string, 0, len(refs))
	for _, r := range refs {
		workflows = append(workflows, map[string]string{"id": r.ID, "name": r.Name, "status": r.Status})
	}
	return map[string]any{
		"workflows": workflows,
		"materials": counts.Materials,
		"versions":  counts.Versions,
		"drafts":    counts.Drafts,
	}
}
