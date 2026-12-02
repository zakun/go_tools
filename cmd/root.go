/*
 * @Author: qizk qizk@mail.open.com.cn
 * @Date: 2024-09-14 17:47:46
 * @LastEditors: qizk qizk@lenovo.home.cn
 * @LastEditTime: 2026-12-02 10:19:33
 * @FilePath: \zk_tools\cmd\root.go
 * @Description: 这是默认设置,请设置`customMade`, 打开koroFileHeader查看配置 进行设置: https://github.com/OBKoro1/koro1FileHeader/wiki/%E9%85%8D%E7%BD%AE
 */
/*
Copyright © 2024 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"os"
	"zk/tools/logger"

	"github.com/spf13/cobra"
)

var logDir string

// rootCmd represents the base command when called without any subcommands
var rootCmd = &cobra.Command{
	Use:     "tools",
	Short:   "A common tools for daily work",
	Long:    ``,
	Version: "1.0.0",
	// 所有子命令执行前统一初始化日志：建目录、开文件，失败则直接报错退出，
	// 不再出现「runtime 不存在 → 日志静默丢失」。
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		return logger.Init(logDir)
	},
	// Uncomment the following line if your bare application
	// has an action associated with it:
	// Run: func(cmd *cobra.Command, args []string) { },
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() {
	err := rootCmd.Execute()
	// 关掉日志句柄，确保缓冲内容落盘
	_ = logger.Close()
	if err != nil {
		os.Exit(1)
	}
}

func init() {
	// Here you will define your flags and configuration settings.
	// Cobra supports persistent flags, which, if defined here,
	// will be global for your application.

	// rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is $HOME/.tools.yaml)")
	rootCmd.PersistentFlags().StringVar(&logDir, "log-dir", logger.DefaultDir, "日志目录，按天生成 YYYY_MM_DD_app.log")

	// Cobra also supports local flags, which will only run
	// when this action is called directly.
	// rootCmd.Flags().BoolP("toggle", "t", false, "Help message for toggle")
}
