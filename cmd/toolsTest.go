/*
 * @Description: 自检命令。原本是一个空壳 demo（--name/-t 两个 flag 绑了变量却从未使用），
 * 现改为真正有用的环境自检：确认 my.ini 已加载、指定配置段的必需项齐全。
 */
package cmd

import (
	"fmt"

	"zk/tools/config"
	"zk/tools/logger"

	"github.com/spf13/cobra"
)

var toolsTestDB string

var toolsCmd = &cobra.Command{
	Use:    "tools-test",
	Short:  "自检：确认 my.ini 已加载、指定数据库配置段必需项齐全",
	Hidden: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if !config.Conf.HasSection(toolsTestDB) {
			return fmt.Errorf("my.ini 中不存在配置段 %q", toolsTestDB)
		}

		// 逐个校验必需项，缺哪个当场报出来
		keys := []string{"Host", "Port", "Username", "Password", "Database"}
		values := make(map[string]string, len(keys))
		for _, k := range keys {
			v, err := config.GetString(k, toolsTestDB)
			if err != nil {
				return err
			}
			values[k] = v
		}

		// 不打印密码明文，只标记是否已配置
		logger.Info("tools-test ok: 配置段=%s, host=%s, port=%s, user=%s, db=%s, password=%s",
			toolsTestDB, values["Host"], values["Port"], values["Username"], values["Database"], mask(values["Password"]))

		return nil
	},
}

func mask(s string) string {
	if s == "" {
		return "(空)"
	}
	return "***"
}

func init() {
	toolsCmd.Flags().StringVar(&toolsTestDB, "db", "db_local", "要检查的数据库配置段名（my.ini 中的 section）")

	rootCmd.AddCommand(toolsCmd)
}
