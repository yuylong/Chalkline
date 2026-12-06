package app

// permission_test.go：「流程配置」写操作门禁的纯函数单测。
// 事务与对象级权限路径由集成测试覆盖（同 planning_test.go 的约定）。

import (
	"testing"

	"github.com/yuylong/Chalkline/internal/domain/identity"
)

// TestRequirePM 验证 requirePM：pm 与 admin 放行，其余全局角色 403 ROLE_REQUIRED。
func TestRequirePM(t *testing.T) {
	cases := []struct {
		name  string
		roles identity.Roles
		want  bool // true = 有权限
	}{
		{"admin 恒真", identity.Roles{identity.RoleAdmin}, true},
		{"pm", identity.Roles{identity.RolePM}, true},
		{"pm + dev", identity.Roles{identity.RolePM, identity.RoleDev}, true},
		{"dev", identity.Roles{identity.RoleDev}, false},
		{"reviewer + qa", identity.Roles{identity.RoleReviewer, identity.RoleQA}, false},
		{"无角色", identity.Roles{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := requirePM(Actor{Roles: tc.roles}, "管理工作流模板")
			if tc.want {
				if err != nil {
					t.Fatalf("应当放行，实际 %v", err)
				}
				return
			}
			ae, ok := err.(*Error)
			if !ok || ae.Status != 403 || ae.Code != "ROLE_REQUIRED" {
				t.Fatalf("应返回 403 ROLE_REQUIRED，实际 %#v", err)
			}
		})
	}
}
