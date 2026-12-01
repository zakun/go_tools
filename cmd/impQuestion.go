/*
 * @Author: qizk qizk@mail.open.com.cn
 * @Date: 2024-09-18 10:52:13
 * @LastEditors: qizk qizk@lenovo.home.cn
 * @LastEditTime: 2026-12-01 16:49:35
 * @FilePath: \zk_tools\cmd\impQuestion.go
 * @Description: 这是默认设置,请设置`customMade`, 打开koroFileHeader查看配置 进行设置: https://github.com/OBKoro1/koro1FileHeader/wiki/%E9%85%8D%E7%BD%AE
 */
/*
Copyright © 2024 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"fmt"
	"os"
	"zk/tools/config"
	"zk/tools/import_question"

	"github.com/spf13/cobra"
)

// impQuestionCmd represents the impQuestion command
var (
	impDB  string
	impDir string
)

var impQuestionCmd = &cobra.Command{
	Use:   "imp-question",
	Short: "职导狮导题",
	Long:  ``,
	RunE: func(cmd *cobra.Command, args []string) error {
		if impDB == "" {
			return fmt.Errorf("--db 不能为空，需指定 my.ini 中的配置段名")
		}
		if !config.Conf.HasSection(impDB) {
			return fmt.Errorf("my.ini 中不存在配置段 %q，请检查 --db（如 db_default / db_kaopei / db_local）", impDB)
		}

		info, err := os.Stat(impDir)
		if err != nil {
			return fmt.Errorf("数据目录不可用: %w", err)
		}
		if !info.IsDir() {
			return fmt.Errorf("--dir 需要指向目录，当前是文件: %v", impDir)
		}

		imp := import_question.NewCMD_ZDS_QSP("ZDS_IMP_QUESTION", impDB, impDir)
		imp.Run()
		return nil
	},
}

func init() {
	impQuestionCmd.Flags().StringVar(&impDB, "db", "db_default", "数据库配置段名（my.ini 中的 section），默认 db_default")
	impQuestionCmd.Flags().StringVar(&impDir, "dir", "./runtime/xlsx", "存放科目 Excel 的目录（每个 .xlsx 文件名即科目名）")

	rootCmd.AddCommand(impQuestionCmd)

	// Here you will define your flags and configuration settings.

	// Cobra supports Persistent Flags which will work for this command
	// and all subcommands, e.g.:
	// impQuestionCmd.PersistentFlags().String("foo", "", "A help for foo")

	// Cobra supports local flags which will only run when this command
	// is called directly, e.g.:
	// impQuestionCmd.Flags().BoolP("toggle", "t", false, "Help message for toggle")
}
