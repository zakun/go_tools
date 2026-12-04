/*
 * @Author: qizk qizk@mail.open.com.cn
 * @Date: 2024-05-23 11:29:00
 * @LastEditors: qizk qizk@lenovo.home.cn
 * @LastEditTime: 2026-12-01 20:35:43
 * @FilePath: \helloworld\database\database.go
 * @Description: GORM 连接管理，按配置段名缓存连接池
 */
package database

import (
	"fmt"
	"sync"
	"time"

	"zk/tools/config"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// 每个配置段（db_default / db_kaopei / db_local ...）复用同一个连接池
var (
	connMu sync.Mutex
	conns  = make(map[string]*gorm.DB)
)

// Db 返回默认库连接
func Db(dbName string) *gorm.DB {
	return DbName(dbName)
}

// DbName 返回指定配置段对应的连接，首次调用时建立并缓存
func DbName(name string) *gorm.DB {
	connMu.Lock()
	defer connMu.Unlock()

	if conn, ok := conns[name]; ok {
		return conn
	}

	conn, err := connection(name)
	if err != nil {
		panic(err)
	}

	conns[name] = conn
	return conn
}

// Close 关闭所有已缓存的连接，一般只在退出前调用
func Close() error {
	connMu.Lock()
	defer connMu.Unlock()

	var firstErr error
	for name, conn := range conns {
		sqlDB, err := conn.DB()
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if err := sqlDB.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		delete(conns, name)
	}

	return firstErr
}

// connection 声明为变量，便于单测中替换实现
var connection = func(name string) (*gorm.DB, error) {
	var (
		port     string
		host     string
		username string
		password string
		database string
	)

	// 缺段/缺 key 直接返回明确错误，不再拿空串去连库
	fields := []struct {
		key string
		dst *string
	}{
		{"Port", &port},
		{"Host", &host},
		{"Username", &username},
		{"Password", &password},
		{"Database", &database},
	}
	for _, f := range fields {
		v, err := config.GetString(f.key, name)
		if err != nil {
			return nil, fmt.Errorf("读取数据库配置(%s)失败: %w", name, err)
		}
		*f.dst = v
	}

	dsn := fmt.Sprintf("%v:%v@tcp(%v:%v)/%v?charset=utf8&parseTime=True&loc=Local", username, password, host, port, database)

	conn, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		SkipDefaultTransaction: true,
		// Logger:                 logger.Default.LogMode(logger.Info),
	})
	if err != nil {
		return nil, fmt.Errorf("connect %s failed: %w", name, err)
	}

	sqlDB, err := conn.DB()
	if err != nil {
		return nil, fmt.Errorf("get sql.DB of %s failed: %w", name, err)
	}
	// 连接池参数：上限与导入并发（--workers 上限 16）留出主协程余量，
	// 空闲连接数不小于常用并发，避免每次查询都重新握手；
	// 生命周期不能是 0（永不过期），否则 MySQL 侧 wait_timeout 掐断的长连接
	// 会被继续使用，报 invalid connection。
	sqlDB.SetMaxOpenConns(20)
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	sqlDB.SetConnMaxIdleTime(5 * time.Minute)

	return conn, nil
}
