package core

import "testing"

func TestIsGeneralSubcontractor(t *testing.T) {
	cases := []struct {
		name string
		user *Principal
		want bool
	}{
		{name: "通用分包单位-劳务", user: &Principal{Role: RoleLabor, Unit: "通用分包"}, want: true},
		{name: "通用分包四字别名-劳务", user: &Principal{Role: RoleLabor, UnitShort: "通用分包"}, want: true},
		{name: "通用分包姓名-劳务", user: &Principal{Role: RoleLabor, Name: "通用分包"}, want: true},
		{name: "普通劳务", user: &Principal{Role: RoleLabor, Unit: "中建三局劳务", UnitShort: "三局劳务"}, want: false},
		{name: "审批角色同单位不受限", user: &Principal{Role: RoleManager, Unit: "通用分包"}, want: false},
		{name: "空主体", user: nil, want: false},
	}
	for _, tc := range cases {
		if got := tc.user.IsGeneralSubcontractor(); got != tc.want {
			t.Fatalf("%s：期望 %v，实际 %v", tc.name, tc.want, got)
		}
	}
}
