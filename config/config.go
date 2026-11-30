package config

import (
	"os"
	"path/filepath"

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

func Get(key string, section ...any) *ini.Key {
	var sec string
	if len(section) > 0 {
		sec = section[0].(string)
	} else {
		sec = ""
	}

	return Conf.Section(sec).Key(key)
}
