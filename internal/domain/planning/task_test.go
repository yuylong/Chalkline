package planning

import (
	"errors"
	"testing"
	"time"
)

// 任务计划日期：可空；同时设置时 ends_on 不得早于 starts_on。
func TestValidateSchedule(t *testing.T) {
	day := func(s string) time.Time {
		v, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatalf("parse %s: %v", s, err)
		}
		return v
	}
	if err := ValidateSchedule(time.Time{}, time.Time{}); err != nil {
		t.Fatalf("两端为空应合法: %v", err)
	}
	if err := ValidateSchedule(day("2026-12-01"), time.Time{}); err != nil {
		t.Fatalf("只设开始应合法: %v", err)
	}
	if err := ValidateSchedule(time.Time{}, day("2026-12-01")); err != nil {
		t.Fatalf("只设结束应合法: %v", err)
	}
	if err := ValidateSchedule(day("2026-12-01"), day("2026-12-01")); err != nil {
		t.Fatalf("同一天应合法: %v", err)
	}
	if err := ValidateSchedule(day("2026-12-02"), day("2026-12-01")); err == nil {
		t.Fatal("结束早于开始应被拒绝")
	} else if !errors.Is(err, ErrValidation) {
		t.Fatalf("错误应包装 ErrValidation: %v", err)
	}

	var task Task
	if err := task.SetSchedule(day("2026-12-01"), day("2026-12-05")); err != nil {
		t.Fatalf("SetSchedule 合法区间应通过: %v", err)
	}
	if task.StartsOn.IsZero() || task.EndsOn.IsZero() {
		t.Fatalf("SetSchedule 应写入字段: %+v", task)
	}
	if err := task.SetSchedule(day("2026-12-05"), day("2026-12-01")); err == nil {
		t.Fatal("SetSchedule 非法区间应被拒绝")
	}
}

// bug 类型规则（docs/domain/model.md「任务拆解规则」）：
// bug 只能作为一级任务、不可拆解；修复是原子工作。
func TestBugKindRules(t *testing.T) {
	if !KindBug.Valid() {
		t.Fatal("bug 应是合法任务类型")
	}

	// 一级 bug 任务合法。
	num, err := FormatTaskNumber("CHK", 12)
	if err != nil {
		t.Fatalf("编号构造失败: %v", err)
	}
	bug, err := NewTask("tsk_1", "prd_1", "itr_1", nil, num, "登录页白屏", KindBug, PriorityHigh, "wf-task-bugfix")
	if err != nil {
		t.Fatalf("一级 bug 任务应可创建: %v", err)
	}

	// bug 不可拆解：父是 bug → 拒绝。
	childNum, err := FormatTaskNumber("CHK", 12, 1)
	if err != nil {
		t.Fatalf("子编号构造失败: %v", err)
	}
	parent := bug
	if _, err := NewTask("tsk_2", "prd_1", "itr_1", &parent, childNum, "修复切片", KindDev, PriorityNormal, ""); err == nil {
		t.Fatal("拆解 bug 父任务应被拒绝")
	} else if !errors.Is(err, ErrValidation) {
		t.Errorf("错误应包装 ErrValidation: %v", err)
	}

	// bug 不可作为子任务：子是 bug → 拒绝。
	devNum, _ := FormatTaskNumber("CHK", 13)
	dev, err := NewTask("tsk_3", "prd_1", "itr_1", nil, devNum, "支付流程", KindDev, PriorityNormal, "")
	if err != nil {
		t.Fatalf("一级 dev 任务构造失败: %v", err)
	}
	if _, err := NewTask("tsk_4", "prd_1", "itr_1", &dev, childNum, "子级缺陷", KindBug, PriorityHigh, ""); err == nil {
		t.Fatal("bug 挂为子任务应被拒绝")
	}
}

// 草稿任务规则（docs/domain/model.md「任务草稿」）：
// 任意阶段可建、不占编号；父必须是草稿；bug 规则与深度上限同正式拆解；
// 转正（Promote）才分配编号并失去草稿身份。
func TestNewDraftTaskRules(t *testing.T) {
	// 顶层草稿：无编号也合法。
	d, err := NewDraftTask("tsk_d1", "prd_1", "itr_1", nil, "预研登录方案", KindDev, PriorityNormal, "wf-task-standard")
	if err != nil {
		t.Fatalf("顶层草稿应可创建: %v", err)
	}
	if !d.IsDraft || d.DraftDepth != 1 {
		t.Fatalf("顶层草稿深度应为 1, 实际 %+v", d)
	}
	if err := d.Validate(); err != nil {
		t.Fatalf("草稿应通过校验（无编号）: %v", err)
	}

	// 草稿子任务：父是草稿才可挂。
	child, err := NewDraftTask("tsk_d2", "prd_1", "itr_1", &d, "实现切片 A", KindDev, PriorityNormal, "")
	if err != nil {
		t.Fatalf("草稿子任务应可创建: %v", err)
	}
	if child.DraftDepth != 2 {
		t.Fatalf("草稿子任务深度应为 2, 实际 %d", child.DraftDepth)
	}

	// 深度上限：第 3 层可建、第 4 层拒绝。
	grand, err := NewDraftTask("tsk_d3", "prd_1", "itr_1", &child, "实现切片 A.1", KindDev, PriorityNormal, "")
	if err != nil {
		t.Fatalf("第 3 层草稿应可创建: %v", err)
	}
	if _, err := NewDraftTask("tsk_d4", "prd_1", "itr_1", &grand, "超深草稿", KindDev, PriorityNormal, ""); err == nil {
		t.Fatal("第 4 层草稿应被拒绝（深度 ≤ 3）")
	}

	// 正式父任务不能挂草稿子任务（不变量 5：正式子任务须在允许阶段创建）。
	num, _ := FormatTaskNumber("CHK", 13)
	formal, err := NewTask("tsk_f1", "prd_1", "itr_1", nil, num, "正式任务", KindDev, PriorityNormal, "")
	if err != nil {
		t.Fatalf("正式任务构造失败: %v", err)
	}
	if _, err := NewDraftTask("tsk_d5", "prd_1", "itr_1", &formal, "草稿挂正式", KindDev, PriorityNormal, ""); err == nil {
		t.Fatal("草稿挂正式父任务应被拒绝")
	}

	// bug 规则同正式：bug 草稿不可拆、bug 不可挂为草稿子任务。
	bugDraft, err := NewDraftTask("tsk_d6", "prd_1", "itr_1", nil, "线上白屏", KindBug, PriorityUrgent, "wf-task-bugfix")
	if err != nil {
		t.Fatalf("一级 bug 草稿应可创建: %v", err)
	}
	if _, err := NewDraftTask("tsk_d7", "prd_1", "itr_1", &bugDraft, "拆 bug", KindDev, PriorityNormal, ""); err == nil {
		t.Fatal("bug 草稿不可拆解")
	}
	if _, err := NewDraftTask("tsk_d8", "prd_1", "itr_1", &d, "子级缺陷", KindBug, PriorityHigh, ""); err == nil {
		t.Fatal("bug 不可挂为草稿子任务")
	}

	// 跨产品 / 跨迭代拒绝。
	_, err = NewDraftTask("tsk_d9", "prd_2", "itr_1", &d, "跨产品草稿", KindDev, PriorityNormal, "")
	if err == nil {
		t.Fatal("跨产品草稿子任务应被拒绝")
	}
	_, err = NewDraftTask("tsk_d10", "prd_1", "itr_2", &d, "跨迭代草稿", KindDev, PriorityNormal, "")
	if err == nil {
		t.Fatal("跨迭代草稿子任务应被拒绝")
	}
}

// TestDraftPromote 转正：分配编号、失去草稿身份；仅草稿可转正。
func TestDraftPromote(t *testing.T) {
	d, err := NewDraftTask("tsk_d1", "prd_1", "itr_1", nil, "预研登录方案", KindDev, PriorityNormal, "")
	if err != nil {
		t.Fatalf("草稿构造失败: %v", err)
	}
	num, err := FormatTaskNumber("CHK", 42)
	if err != nil {
		t.Fatalf("编号构造失败: %v", err)
	}
	if err := d.Promote(num); err != nil {
		t.Fatalf("草稿转正应成功: %v", err)
	}
	if d.IsDraft || d.Number != num {
		t.Fatalf("转正后应为正式任务 %s, 实际 %+v", num, d)
	}
	if err := d.Validate(); err != nil {
		t.Fatalf("转正后应通过正式校验: %v", err)
	}

	// 重复转正 / 正式任务转正拒绝。
	if err := d.Promote(num); err == nil {
		t.Fatal("正式任务不可再转正")
	}
}
