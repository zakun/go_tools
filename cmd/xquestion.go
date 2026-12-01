/*
 * @Author: qizk qizk@mail.open.com.cn
 * @Date: 2024-10-15 14:57:33
 * @LastEditors: qizk qizk@lenovo.home.cn
 * @LastEditTime: 2026-12-01 20:58:20
 * @FilePath: \zk_tools\cmd\xquestion.go
 * @Description: 这是默认设置,请设置`customMade`, 打开koroFileHeader查看配置 进行设置: https://github.com/OBKoro1/koro1FileHeader/wiki/%E9%85%8D%E7%BD%AE
 */
package cmd

import (
	"fmt"
	"zk/tools/config"
	"zk/tools/logger"
	"zk/tools/xsearch"

	"github.com/spf13/cobra"
)

// xquestionCmd represents the xquestion command
var answer bool
var dbName string

var xquestionCmd = &cobra.Command{
	Use:   "x-question",
	Short: "x-question",
	Long:  ``,
	RunE: func(cmd *cobra.Command, args []string) error {
		if dbName == "" {
			return fmt.Errorf("--db 不能为空，需指定 my.ini 中的配置段名")
		}
		if !config.Conf.HasSection(dbName) {
			return fmt.Errorf("my.ini 中不存在配置段 %q，请检查 --db（如 db_default / db_kaopei / db_local）", dbName)
		}

		logger.Info("x-question start, db=%v, answer=%v", dbName, answer)
		xsearch.Process(answer, dbName)
		return nil
	},
}

func init() {

	xquestionCmd.Flags().BoolVarP(&answer, "answer", "t", false, "查找试题答案")
	xquestionCmd.Flags().StringVar(&dbName, "db", "db_kaopei", "数据库配置段名（my.ini 中的 section），默认 db_kaopei")

	rootCmd.AddCommand(xquestionCmd)

	// Here you will define your flags and configuration settings.

	// Cobra supports Persistent Flags which will work for this command
	// and all subcommands, e.g.:
	// xquestionCmd.PersistentFlags().String("foo", "", "A help for foo")

	// Cobra supports local flags which will only run when this command
	// is called directly, e.g.:
	// xquestionCmd.Flags().BoolP("toggle", "t", false, "Help message for toggle")
}
