/*
 * @Author: qizk qizk@mail.open.com.cn
 * @Date: 2024-09-18 16:11:12
 * @LastEditors: qizk qizk@lenovo.home.cn
 * @LastEditTime: 2026-12-02 11:14:22
 * @FilePath: \zk_tools\cmd\zkTest.go
 * @Description: 这是默认设置,请设置`customMade`, 打开koroFileHeader查看配置 进行设置: https://github.com/OBKoro1/koro1FileHeader/wiki/%E9%85%8D%E7%BD%AE
 */
/*
Copyright © 2024 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"zk/tools/logger"

	"github.com/spf13/cobra"
)

var isTest bool
var name string

// zkTestCmd represents the zkTest command
var zkTestCmd = &cobra.Command{
	Use:   "demo-test [--name yourname | -t]",
	Short: "test demo cmd",
	Long:  ``,
	RunE: func(cmd *cobra.Command, args []string) error {
		logger.Info(">>> begin demo-test")

		test()

		logger.Info(">>> end demo-test")
		return nil
	},
}

func init() {

	zkTestCmd.Flags().StringVar(&name, "name", "zk", "name from cmd")
	zkTestCmd.Flags().BoolVarP(&isTest, "test", "t", false, "test from cmd")

	rootCmd.AddCommand(zkTestCmd)
	// Here you will define your flags and configuration settings.

	// Cobra supports Persistent Flags which will work for this command
	// and all subcommands, e.g.:
	// zkTestCmd.PersistentFlags().String("foo", "", "A help for foo")

	// Cobra supports local flags which will only run when this command
	// is called directly, e.g.:
	// zkTestCmd.Flags().BoolP("toggle", "t", false, "Help message for toggle")
}

func test() {

	logger.Info("=== demo-test called ===")
}
