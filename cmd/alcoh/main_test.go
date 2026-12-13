package main

import "testing"

// TestTailnetSessionCWD 校验 tailnet 直连的会话工作目录解析：
// 显式 --cwd 原样作为对方路径且不打开选择器；未给出时用对方根目录并打开选择器。
func TestTailnetSessionCWD(t *testing.T) {
	cases := []struct {
		name          string
		cwd           string
		explicit      bool
		wantCwd       string
		wantDirPicker bool
	}{
		{"未指定默认打开选择器", "", false, "/", true},
		{"显式路径", "/home/alice/project", true, "/home/alice/project", false},
		{"显式空串回退选择器", "   ", true, "/", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotCwd, gotPicker := tailnetSessionCWD(tc.cwd, tc.explicit)
			if gotCwd != tc.wantCwd || gotPicker != tc.wantDirPicker {
				t.Fatalf("tailnetSessionCWD(%q, %v) = (%q, %v), want (%q, %v)",
					tc.cwd, tc.explicit, gotCwd, gotPicker, tc.wantCwd, tc.wantDirPicker)
			}
		})
	}
}
