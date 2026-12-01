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
	port := config.Get("Port", name).String()
	host := config.Get("Host", name).String()
	username := config.Get("Username", name).String()
	password := config.Get("Password", name).String()
	database := config.Get("Database", name).String()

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
	// 连接池参数，避免默认无限增长
	sqlDB.SetMaxOpenConns(20)
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetConnMaxLifetime(0)

	return conn, nil
}
