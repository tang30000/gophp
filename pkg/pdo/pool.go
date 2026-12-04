package pdo

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

// ConnectionPool manages database connections at the process level.
type ConnectionPool struct {
	pools sync.Map // map[string]*sql.DB
}

var instance *ConnectionPool
var once sync.Once

// GetPool returns the singleton instance of ConnectionPool.
func GetPool() *ConnectionPool {
	once.Do(func() {
		instance = &ConnectionPool{}
	})
	return instance
}

// GetConnection returns an existing connection or creates a new one.
func (cp *ConnectionPool) GetConnection(dsn string, maxOpen int, maxIdle int, maxLifetime int) (*sql.DB, error) {
	// 1. Try to load from cache
	if val, ok := cp.pools.Load(dsn); ok {
		db := val.(*sql.DB)
		// Verify connection is still alive (with 5s timeout)
		pingCtx, pingCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer pingCancel()
		if err := db.PingContext(pingCtx); err == nil {
			return db, nil
		}
		// If ping fails, close and remove it, then recreate
		db.Close()
		cp.pools.Delete(dsn)
	}

	// 2. Create new connection
	// Expected format: user:password@tcp(127.0.0.1:3306)/dbname
	// Note: Validation of DSN is delegated to sql.Open
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}

	// 3. Configure Pool
	db.SetMaxOpenConns(maxOpen)
	db.SetMaxIdleConns(maxIdle)
	if maxLifetime > 0 {
		db.SetConnMaxLifetime(time.Duration(maxLifetime) * time.Second)
	}

	// 4. Test connection immediately (with 5s timeout)
	testCtx, testCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer testCancel()
	if err := db.PingContext(testCtx); err != nil {
		db.Close()
		return nil, fmt.Errorf("MySQL connection failed (timeout 5s): %w", err)
	}

	// 5. Store in map
	cp.pools.Store(dsn, db)
	return db, nil
}

// CloseAll closes all connections in the pool.
func (cp *ConnectionPool) CloseAll() {
	cp.pools.Range(func(key, value interface{}) bool {
		if db, ok := value.(*sql.DB); ok {
			db.Close()
		}
		return true
	})
}
