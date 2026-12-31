package project

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFallbackWhenFileMissing(t *testing.T) {
	registry, err := Load(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatalf("Load missing file: %v", err)
	}
	if registry.DefaultCode != "chuneng2" {
		t.Fatalf("default code = %q, want chuneng2", registry.DefaultCode)
	}
	def := registry.Default()
	if def == nil || def.AdminName() != "武汉楚能二期" || def.EffectiveMobileName() != "武汉储能二期" {
		t.Fatalf("unexpected default project: %+v", def)
	}
	if def.Mobile.MobileKey(def.Code) != "chuneng2-mobile" {
		t.Fatalf("default mobile key = %q", def.Mobile.MobileKey(def.Code))
	}
	list := registry.PublicList()
	if len(list.Projects) != 1 || list.Projects[0].Code != "chuneng2" {
		t.Fatalf("unexpected public list: %+v", list)
	}
}

func TestRegistrySupportsMultipleProjectsAndMobileBinding(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "projects.json")
	content := `{
	  "defaultProject": "chuneng2",
	  "projects": [
	    {
	      "code": "chuneng2", "name": "武汉楚能二期", "mobileName": "武汉储能二期",
	      "default": true, "enabled": true,
	      "mobile": { "key": "chuneng2-mobile", "enabled": true }
	    },
	    {
	      "code": "test2", "name": "测试项目二期", "mobileName": "测试移动端",
	      "enabled": true,
	      "mobile": { "key": "test2-mobile", "enabled": false },
	      "features": { "disabledModules": ["live"] }
	    },
	    {
	      "code": "off", "name": "停用项目", "enabled": false
	    }
	  ]
	}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	registry, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := len(registry.EnabledProjects()); got != 2 {
		t.Fatalf("enabled projects = %d, want 2", got)
	}
	if got := len(registry.PublicList().Projects); got != 2 {
		t.Fatalf("public projects = %d, want 2 (disabled hidden)", got)
	}

	// 支持按项目标识、移动端标识、管理台名称 / 移动端名称解析
	for _, input := range []string{"chuneng2", "chuneng2-mobile", "武汉楚能二期", "武汉储能二期", "TEST2", "test2-mobile"} {
		if resolved := registry.ResolveActive(input); resolved == nil {
			t.Fatalf("ResolveActive(%q) = nil", input)
		}
	}
	if registry.ResolveActive("off") != nil {
		t.Fatal("disabled project must not resolve as active")
	}
	if registry.ResolveActive("none") != nil {
		t.Fatal("unknown project must not resolve")
	}

	second := registry.Lookup("test2")
	if second == nil || second.AdminName() != "测试项目二期" || second.EffectiveMobileName() != "测试移动端" {
		t.Fatalf("unexpected test2 project: %+v", second)
	}
	if !second.ModuleDisabled("live") || second.ModuleDisabled("map") {
		t.Fatalf("unexpected disabled modules: %+v", second.Features.DisabledModules)
	}
	if list := registry.PublicList().Projects; list[1].MobileName != "测试移动端" ||
		list[1].MobileEnabled || list[1].MobileKey != "test2-mobile" {
		t.Fatalf("unexpected public project: %+v", list[1])
	}
}

func TestRegistryRejectsInvalidConfig(t *testing.T) {
	cases := map[string]ConfigFile{
		"empty": {},
		"duplicate code": {Projects: []*Project{
			{Code: "a1", Name: "A"}, {Code: "a1", Name: "B"},
		}},
		"duplicate mobile key": {Projects: []*Project{
			{Code: "a1", Name: "A", Mobile: Mobile{Key: "same"}},
			{Code: "b1", Name: "B", Mobile: Mobile{Key: "same"}},
		}},
		"missing default project": {DefaultProject: "nope", Projects: []*Project{{Code: "a1", Name: "A"}}},
		"invalid code":            {Projects: []*Project{{Code: "A", Name: "A"}}},
		"default disabled": {
			DefaultProject: "a1",
			Projects:       []*Project{{Code: "a1", Name: "A", Enabled: boolPtr(false)}},
		},
	}
	for name, file := range cases {
		t.Run(name, func(t *testing.T) {
			copied := file
			if _, err := newRegistry(&copied); err == nil {
				t.Fatal("expected error, got nil")
			}
		})
	}
}

func TestContextUsesRequestProjectAndFallsBackToDefault(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "projects.json")
	content := `{"defaultProject":"chuneng2","projects":[
	  {"code":"chuneng2","name":"武汉楚能二期","mobileName":"武汉储能二期"},
	  {"code":"test2","name":"测试项目二期","mobileName":"测试移动端","features":{"disabledModules":["live"]}}
	]}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	registry, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	previous := Current()
	SetRegistry(registry)
	t.Cleanup(func() { SetRegistry(previous) })

	// 未注入上下文时回退默认项目
	if Code(context.Background()) != "chuneng2" {
		t.Fatalf("default context code = %q", Code(context.Background()))
	}
	if ModuleDisabled(context.Background(), "live") {
		t.Fatal("default project should not disable live")
	}

	second := registry.Lookup("test2")
	ctx := WithContext(context.Background(), second)
	if Code(ctx) != "test2" {
		t.Fatalf("context code = %q, want test2", Code(ctx))
	}
	if Effective(ctx) != second {
		t.Fatal("Effective should return request project")
	}
	if !ModuleDisabled(ctx, "live") || ModuleDisabled(ctx, "map") {
		t.Fatal("module disabled check mismatch for test2")
	}
	// 项目上下文互不影响
	if Code(context.Background()) != "chuneng2" {
		t.Fatal("background context must remain default")
	}
}

func boolPtr(value bool) *bool { return &value }
