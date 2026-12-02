package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/ini.v1"
)

const fileName = "my.ini"

var Conf *ini.File

func init() {
	if Conf == nil {
		var err error
		Conf, err = ini.Load(locate())
		if err != nil {
			panic(err)
		}
	}
}

// locate 从当前目录逐级向上查找 my.ini，便于在子目录或 go test 中运行
func locate() string {
	dir, err := os.Getwd()
	if err != nil {
		return fileName
	}

	for i := 0; i < 4; i++ {
		p := filepath.Join(dir, fileName)
		if _, err := os.Stat(p); err == nil {
			return p
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	return fileName
}

// Get 读取配置项，section 省略时读 ini 的 DEFAULT 段。
//
// 签名收窄为 ...string：原先 ...any + section[0].(string) 在传错类型时会直接 panic，
// 且属于运行期才暴露的类型错误。缺失的 key/section 会返回空 Key（String() 为 ""），
// 需要「缺失即报错」请用 GetString。
func Get(key string, section ...string) *ini.Key {
	sec := ""
	if len(section) > 0 {
		sec = section[0]
	}

	return Conf.Section(sec).Key(key)
}

// GetString 读取配置项，并要求配置段与 key 都存在。
// 缺段、缺 key、值为空都会返回明确错误，避免拿着空串去连库再报一个看不懂的驱动错误。
func GetString(key string, section ...string) (string, error) {
	if len(section) > 1 {
		return "", fmt.Errorf("config.GetString: section 最多传一个，实际 %d 个: %v", len(section), section)
	}

	sec := ""
	if len(section) == 1 {
		sec = section[0]
	}

	if sec != "" && !Conf.HasSection(sec) {
		return "", fmt.Errorf("my.ini 中不存在配置段 %q", sec)
	}

	v := strings.TrimSpace(Conf.Section(sec).Key(key).String())
	if v == "" {
		return "", fmt.Errorf("my.ini 缺少配置项: 段 %q, key %q", sec, key)
	}

	return v, nil
}
