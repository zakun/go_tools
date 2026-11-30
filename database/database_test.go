package database

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"
)

// reset 清空缓存并还原 connection，保证用例之间互不影响
func reset(t *testing.T) {
	t.Helper()

	connMu.Lock()
	conns = make(map[string]*gorm.DB)
	connMu.Unlock()
}

// TestDbNameCachesPerSection 校验同一配置段只建立一次连接（原 Bug：变量遮蔽导致每次调用都新建连接池）
func TestDbNameCachesPerSection(t *testing.T) {
	orig := connection
	defer func() { connection = orig; reset(t) }()
	reset(t)

	var calls int32
	connection = func(name string) (*gorm.DB, error) {
		atomic.AddInt32(&calls, 1)
		// 放大竞态窗口，验证加锁有效
		time.Sleep(20 * time.Millisecond)
		return &gorm.DB{Config: &gorm.Config{}}, nil
	}

	// 并发 100 次取同一个库
	var wg sync.WaitGroup
	results := make([]*gorm.DB, 100)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = DbName("db_default")
		}(i)
	}
	wg.Wait()

	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("db_default 建连次数 = %d, 期望 1", got)
	}
	for i, r := range results {
		if r == nil {
			t.Fatalf("第 %d 次返回 nil", i)
		}
		if r != results[0] {
			t.Fatalf("第 %d 次返回了不同的连接实例", i)
		}
	}
}

// TestDbNameDifferentSections 校验不同配置段各自缓存，互不复用
func TestDbNameDifferentSections(t *testing.T) {
	orig := connection
	defer func() { connection = orig; reset(t) }()
	reset(t)

	var mu sync.Mutex
	count := map[string]int{}
	connection = func(name string) (*gorm.DB, error) {
		mu.Lock()
		count[name]++
		mu.Unlock()
		return &gorm.DB{Config: &gorm.Config{}}, nil
	}

	a1 := DbName("db_default")
	a2 := DbName("db_default")
	b1 := DbName("db_kaopei")
	b2 := DbName("db_kaopei")

	if a1 != a2 {
		t.Fatal("db_default 两次取到的连接不一致")
	}
	if b1 != b2 {
		t.Fatal("db_kaopei 两次取到的连接不一致")
	}
	if a1 == b1 {
		t.Fatal("不同配置段返回了同一个连接")
	}
	if count["db_default"] != 1 || count["db_kaopei"] != 1 {
		t.Fatalf("建连次数异常: %v", count)
	}
}

// TestDbNameErrorNotCached 校验建连失败不会被缓存，下次调用仍会重试
func TestDbNameErrorNotCached(t *testing.T) {
	orig := connection
	defer func() { connection = orig; reset(t) }()
	reset(t)

	var calls int32
	connection = func(name string) (*gorm.DB, error) {
		atomic.AddInt32(&calls, 1)
		return nil, fmt.Errorf("mock connect error")
	}

	for i := 0; i < 3; i++ {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("期望 panic")
				}
			}()
			DbName("db_default")
		}()
	}

	if got := atomic.LoadInt32(&calls); got != 3 {
		t.Fatalf("失败连接应每次重试，实际建连次数 = %d", got)
	}
}
