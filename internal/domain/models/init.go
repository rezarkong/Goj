package models

import (
	"context"
	"gin_gorm_oj/internal/platform/config"
	"log"
	"runtime"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

var (
	DB  *gorm.DB
	RDB *redis.Client
)

func InitFromEnv() error {
	db := Init()
	if db == nil {
		return gorm.ErrInvalidDB
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	sqlDB.SetMaxIdleConns(config.GetInt("DB_MAX_IDLE_CONNS", 10))
	sqlDB.SetMaxOpenConns(config.GetInt("DB_MAX_OPEN_CONNS", 100))
	sqlDB.SetConnMaxLifetime(time.Duration(config.GetInt("DB_CONN_MAX_LIFETIME_MIN", 30)) * time.Minute)
	sqlDB.SetConnMaxIdleTime(time.Duration(config.GetInt("DB_CONN_MAX_IDLE_TIME_MIN", 10)) * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		return err
	}

	rdb := InitRedis()
	if err := rdb.Ping(ctx).Err(); err != nil {
		return err
	}
	DB = db
	RDB = rdb
	if config.GetBool("DB_AUTO_MIGRATE", false) {
		if err := db.AutoMigrate(&OutboxEvent{}); err != nil {
			log.Printf("auto migrate warning: %v", err)
		}
		if err := ensureSubmitColumns(db); err != nil {
			log.Printf("ensure submit columns warning: %v", err)
		}
	}
	if config.GetBool("DB_AUTO_INDEX", false) {
		if err := ensureIndexes(db); err != nil {
			log.Printf("ensure indexes warning: %v", err)
		}
	}
	return nil
}

func Init() *gorm.DB {
	dsn := config.GetString("MYSQL_DSN", "")
	if dsn == "" {
		return nil
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil
	}
	return db
}

func InitRedis() *redis.Client {
	poolSize := config.GetInt("REDIS_POOL_SIZE", runtime.GOMAXPROCS(0)*10)
	if poolSize < 1 {
		poolSize = runtime.GOMAXPROCS(0) * 10
	}
	minIdle := config.GetInt("REDIS_MIN_IDLE_CONNS", 10)
	if minIdle < 0 {
		minIdle = 0
	}
	dialTimeout := time.Duration(config.GetInt("REDIS_DIAL_TIMEOUT_MS", 1000)) * time.Millisecond
	if dialTimeout <= 0 {
		dialTimeout = time.Second
	}
	readTimeout := time.Duration(config.GetInt("REDIS_READ_TIMEOUT_MS", 500)) * time.Millisecond
	if readTimeout <= 0 {
		readTimeout = 500 * time.Millisecond
	}
	writeTimeout := time.Duration(config.GetInt("REDIS_WRITE_TIMEOUT_MS", 500)) * time.Millisecond
	if writeTimeout <= 0 {
		writeTimeout = 500 * time.Millisecond
	}
	poolTimeout := time.Duration(config.GetInt("REDIS_POOL_TIMEOUT_MS", 500)) * time.Millisecond
	if poolTimeout <= 0 {
		poolTimeout = 500 * time.Millisecond
	}
	var rdb = redis.NewClient(&redis.Options{
		Addr:         getEnv("REDIS_ADDR", "localhost:6379"),
		Password:     getEnv("REDIS_PASSWORD", ""),
		DB:           getEnvInt("REDIS_DB", 0),
		PoolSize:     poolSize,
		MinIdleConns: minIdle,
		DialTimeout:  dialTimeout,
		ReadTimeout:  readTimeout,
		WriteTimeout: writeTimeout,
		PoolTimeout:  poolTimeout,
		MaxRetries:   config.GetInt("REDIS_MAX_RETRIES", 2),
	})
	return rdb
}

func HealthCheck(ctx context.Context) error {
	if DB == nil || RDB == nil {
		return gorm.ErrInvalidDB
	}
	sqlDB, err := DB.DB()
	if err != nil {
		return err
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		return err
	}
	if err := RDB.Ping(ctx).Err(); err != nil {
		return err
	}
	return nil
}

func Close() error {
	if RDB != nil {
		if err := RDB.Close(); err != nil {
			return err
		}
	}
	if DB != nil {
		sqlDB, err := DB.DB()
		if err != nil {
			return err
		}
		if err := sqlDB.Close(); err != nil {
			return err
		}
	}
	return nil
}

func getEnv(key, fallback string) string     { return config.GetString(key, fallback) }
func getEnvInt(key string, fallback int) int { return config.GetInt(key, fallback) }

func ensureIndexes(db *gorm.DB) error {
	type indexDDL struct {
		table string
		name  string
		ddl   string
	}
	indexes := []indexDDL{
		{
			table: "submit_basic",
			name:  "idx_submit_user_status_time",
			ddl:   "CREATE INDEX idx_submit_user_status_time ON submit_basic (user_identity, status, created_at)",
		},
		{
			table: "submit_basic",
			name:  "idx_submit_problem_status_time",
			ddl:   "CREATE INDEX idx_submit_problem_status_time ON submit_basic (problem_identity, status, created_at)",
		},
		{
			table: "problem_basic",
			name:  "idx_problem_title_author",
			ddl:   "CREATE INDEX idx_problem_title_author ON problem_basic (title, author)",
		},
		{
			table: "outbox_event",
			name:  "idx_outbox_status_next_retry_id",
			ddl:   "CREATE INDEX idx_outbox_status_next_retry_id ON outbox_event (status, next_retry_at, id)",
		},
	}
	for _, idx := range indexes {
		var count int64
		if err := db.Raw(
			"SELECT COUNT(1) FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = ? AND index_name = ?",
			idx.table, idx.name,
		).Scan(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			continue
		}
		if err := db.Exec(idx.ddl).Error; err != nil {
			return err
		}
	}
	return nil
}

func ensureSubmitColumns(db *gorm.DB) error {
	if !db.Migrator().HasTable(&SubmitBasic{}) {
		return nil
	}
	if !db.Migrator().HasColumn(&SubmitBasic{}, "time") {
		if err := db.Migrator().AddColumn(&SubmitBasic{}, "time"); err != nil {
			return err
		}
	}
	if !db.Migrator().HasColumn(&SubmitBasic{}, "memory") {
		if err := db.Migrator().AddColumn(&SubmitBasic{}, "memory"); err != nil {
			return err
		}
	}
	return nil
}
