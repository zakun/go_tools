/*
 * @Author: qizk qizk@mail.open.com.cn
 * @Date: 2024-10-15 14:57:33
 * @LastEditors: qizk qizk@lenovo.home.cn
 * @LastEditTime: 2026-12-01 20:33:51
 * @FilePath: \zk_tools\cmd\xquestion.go
 * @Description: 这是默认设置,请设置`customMade`, 打开koroFileHeader查看配置 进行设置: https://github.com/OBKoro1/koro1FileHeader/wiki/%E9%85%8D%E7%BD%AE
 */
package cmd

import (
	"zk/tools/logger"
	"zk/tools/xsearch"

	"github.com/spf13/cobra"
)

// xquestionCmd represents the xquestion command
var answer bool

var xquestionCmd = &cobra.Command{
	Use:   "x-question",
	Short: "x-question",
	Long:  ``,
	Run: func(cmd *cobra.Command, args []string) {
		xsearch.Process(answer, "db_local")
		logger.Info("answer: %v", answer)
	},
}

func init() {

	xquestionCmd.Flags().BoolVarP(&answer, "answer", "t", false, "查找试题答案")

	rootCmd.AddCommand(xquestionCmd)

	// Here you will define your flags and configuration settings.

	// Cobra supports Persistent Flags which will work for this command
	// and all subcommands, e.g.:
	// xquestionCmd.PersistentFlags().String("foo", "", "A help for foo")

	// Cobra supports local flags which will only run when this command
	// is called directly, e.g.:
	// xquestionCmd.Flags().BoolP("toggle", "t", false, "Help message for toggle")
}
