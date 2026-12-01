/*
 * @Author: qizk qizk@mail.open.com.cn
 * @Date: 2024-08-06 16:56:58
 * @LastEditors: qizk qizk@mail.open.com.cn
 * @LastEditTime: 2024-09-02 17:47:51
 * @FilePath: \helloworld\common\func.go
 * @Description: 这是默认设置,请设置`customMade`, 打开koroFileHeader查看配置 进行设置: https://github.com/OBKoro1/koro1FileHeader/wiki/%E9%85%8D%E7%BD%AE
 */
/*
 * @Author: qizk qizk@mail.open.com.cn
 * @Date: 2024-05-16 14:29:16
 * @LastEditors: qizk qizk@mail.open.com.cn
 * @LastEditTime: 2024-09-02 16:54:23
 * @FilePath: \helloworld\common\func.go
 * @Description: 这是默认设置,请设置`customMade`, 打开koroFileHeader查看配置 进行设置: https://github.com/OBKoro1/koro1FileHeader/wiki/%E9%85%8D%E7%BD%AE
 */
package common

import (
	"fmt"
)

// 注意：这里刻意不提供 CheckError 之类的「出错就 panic」helper。
// 库里几十万行数据、几十个文件，任何一行坏数据都不该让整个进程退出，
// 错误一律通过返回值向上传递，由调用方决定跳过、记录还是中断。

func Info(format string, v ...any) {
	if v != nil {
		fmt.Printf("[Info] "+format+"\n", v...)
	} else {
		fmt.Println(format)
	}
}

func Error(format string, v ...any) {
	if v != nil {
		fmt.Printf("[Error] "+format+"\n", v...)
	} else {
		fmt.Println(format)
	}
}

func UniqueString(s []string) []string {
	m1 := make(map[string]bool)
	result := []string{}

	for _, val := range s {
		if !m1[val] {
			m1[val] = true
			result = append(result, val)
		}
	}
	return result
}
