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
	impDB      string
	impDir     string
	impUid     int
	impSource  string
	impBatch   int
	impDryRun  bool
	impWorker  int
	impSubject []string
)

var impQuestionCmd = &cobra.Command{
	Use:   "imp-question",
	Short: "职导狮导题",
	Long: `按科目 Excel 导入题目。

导入前会删除「同一 uid + 同一 from」的旧题，因此同一批数据可以反复导入覆盖；
uid 和 from 也是写入 question 表时每一行携带的值。`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if impDB == "" {
			return fmt.Errorf("--db 不能为空，需指定 my.ini 中的配置段名")
		}
		if !config.Conf.HasSection(impDB) {
			return fmt.Errorf("my.ini 中不存在配置段 %q，请检查 --db（如 db_local）", impDB)
		}

		if impSource == "" {
			return fmt.Errorf("--from 不能为空：它与 --uid 一起决定哪些旧题会被覆盖")
		}

		info, err := os.Stat(impDir)
		if err != nil {
			return fmt.Errorf("数据目录不可用: %w", err)
		}
		if !info.IsDir() {
			return fmt.Errorf("--dir 需要指向目录，当前是文件: %v", impDir)
		}

		imp := import_question.NewCMD_ZDS_QSP("ZDS_IMP_QUESTION", import_question.Options{
			DBName:   impDB,
			Dir:      impDir,
			Uid:      impUid,
			Source:   impSource,
			Batch:    impBatch,
			DryRun:   impDryRun,
			Workers:  impWorker,
			Subjects: impSubject,
		})

		return imp.Run()
	},
}

func init() {
	impQuestionCmd.Flags().StringVar(&impDB, "db", "db_local", "数据库配置段名（my.ini 中的 section），默认 db_local")
	impQuestionCmd.Flags().StringVar(&impDir, "dir", "./runtime/xlsx", "存放科目 Excel 的目录（每个 .xlsx 文件名即科目名）")
	impQuestionCmd.Flags().IntVar(&impUid, "uid", 36, "写入 question.uid 的值，同时作为旧题识别条件之一")
	impQuestionCmd.Flags().StringVar(&impSource, "from", "zk-20240902-imp", "写入 question.from 的值，同时作为旧题识别条件之一")
	impQuestionCmd.Flags().IntVar(&impBatch, "batch", 100, "分批写入的每批条数")
	impQuestionCmd.Flags().BoolVar(&impDryRun, "dry-run", false, "只解析并校验，报告将删除/写入多少条、哪些行有问题，不实际写库")
	impQuestionCmd.Flags().IntVar(&impWorker, "workers", 0, "并行解析的文件数，0 表示自动（min(CPU 核数, 8)，上限 16）")
	impQuestionCmd.Flags().StringSliceVar(&impSubject, "subject", nil, "只导入指定科目（按 .xlsx 文件名，可逗号分隔或重复传入）；删旧题也只删这些科目")

	rootCmd.AddCommand(impQuestionCmd)

	// Here you will define your flags and configuration settings.

	// Cobra supports Persistent Flags which will work for this command
	// and all subcommands, e.g.:
	// impQuestionCmd.PersistentFlags().String("foo", "", "A help for foo")

	// Cobra supports local flags which will only run when this command
	// is called directly, e.g.:
	// impQuestionCmd.Flags().BoolP("toggle", "t", false, "Help message for toggle")
}
