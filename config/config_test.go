package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/ini.v1"
)

// withConf 用临时 ini 替换全局 Conf，测试结束还原
func withConf(t *testing.T, content string) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "my.ini")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写临时配置失败: %v", err)
	}
	f, err := ini.Load(path)
	if err != nil {
		t.Fatalf("加载临时配置失败: %v", err)
	}

	orig := Conf
	Conf = f
	t.Cleanup(func() { Conf = orig })
}

const sampleINI = `app_mod = develment

[db_x]
Host = 127.0.0.1
Port = 3306
Username = root
Password = secret
Database = zk_test

[db_empty]
Host =
`

func TestGetStringOK(t *testing.T) {
	withConf(t, sampleINI)

	v, err := GetString("Host", "db_x")
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if v != "127.0.0.1" {
		t.Fatalf("期望 127.0.0.1，实际 %q", v)
	}
}

// Get 只做取值，不做校验；缺失时返回空串而不是 panic
func TestGetMissingReturnsEmpty(t *testing.T) {
	withConf(t, sampleINI)

	if v := Get("NotExists", "db_x").String(); v != "" {
		t.Fatalf("缺失 key 应返回空串，实际 %q", v)
	}
	if v := Get("Host", "no_such_section").String(); v != "" {
		t.Fatalf("缺失 section 应返回空串，实际 %q", v)
	}
}

func TestGetStringMissingSection(t *testing.T) {
	withConf(t, sampleINI)

	_, err := GetString("Host", "no_such_section")
	if err == nil {
		t.Fatal("缺 section 应报错")
	}
	if !strings.Contains(err.Error(), "不存在配置段") {
		t.Fatalf("错误信息应说明缺配置段，实际: %v", err)
	}
}

func TestGetStringMissingKey(t *testing.T) {
	withConf(t, sampleINI)

	_, err := GetString("NotExists", "db_x")
	if err == nil {
		t.Fatal("缺 key 应报错")
	}
	if !strings.Contains(err.Error(), "缺少配置项") {
		t.Fatalf("错误信息应说明缺配置项，实际: %v", err)
	}
}

func TestGetStringEmptyValue(t *testing.T) {
	withConf(t, sampleINI)

	_, err := GetString("Host", "db_empty")
	if err == nil {
		t.Fatal("值为空应报错，避免拿空串去连库")
	}
}

func TestGetStringTooManySections(t *testing.T) {
	withConf(t, sampleINI)

	_, err := GetString("Host", "db_x", "db_empty")
	if err == nil {
		t.Fatal("section 传多个应报错")
	}
}

// 不传 section 时读 DEFAULT 段
func TestGetStringDefaultSection(t *testing.T) {
	withConf(t, sampleINI)

	v, err := GetString("app_mod")
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if v != "develment" {
		t.Fatalf("期望 develment，实际 %q", v)
	}
}
