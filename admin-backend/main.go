// Command admin-backend is the standalone admin backend for the
// BETBOOM-style sports/esports platform. It manages only lawful event
// information, data display, virtual-points simulation and system
// operations. It never manages real-money gambling funds, withdrawals,
// deposits, or points-to-cash conversion.
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"admin-backend/internal/auth"
	"admin-backend/internal/config"
	"admin-backend/internal/db"
	"admin-backend/internal/handlers"
	"admin-backend/internal/ingest/provider"
	"admin-backend/internal/mail"
	"admin-backend/internal/middleware"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("配置错误: %v", err)
	}
	ctx := context.Background()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("连接数据库失败: %v", err)
	}
	defer pool.Close()

	if err := runMigrations(ctx, pool, cfg.MigrationsDir); err != nil {
		log.Fatalf("执行迁移失败: %v", err)
	}

	if err := maybeCreateInitAdmin(ctx, pool, cfg); err != nil {
		log.Fatalf("创建初始超级管理员失败: %v", err)
	}

	var rdb *redis.Client
	if cfg.RedisAddr != "" {
		rdb = redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
		if _, err := rdb.Ping(ctx).Result(); err != nil {
			log.Printf("警告: Redis 不可用 (%s)，登录锁定与在线统计将降级: %v", cfg.RedisAddr, err)
		}
	} else {
		log.Printf("警告: 未配置 REDIS_ADDR，登录锁定与在线统计将降级")
	}

	// Odds provider framework (0 yuan: no key bought). Without
	// ODDS_API_KEY this is the Noop adapter: empty + not_configured.
	prov := provider.New(provider.Config{
		Provider:  cfg.OddsProvider,
		APIKey:    cfg.OddsAPIKey,
		BaseURL:   cfg.OddsBaseURL,
		SportKeys: cfg.OddsSportKeys,
	})
	log.Printf("odds provider: %s (configured=%v)", prov.Name(), prov.Status().Configured)

	// Mail channel framework (0 yuan: nothing configured). Without
	// MAIL_PROVIDER this is the Noop mailer: forgot-password honestly
	// reports mail_sent:false and no mail is ever sent.
	mailer := mail.New(mail.Config{
		Provider:     cfg.MailProvider,
		SMTPHost:     cfg.SMTPHost,
		SMTPPort:     cfg.SMTPPort,
		SMTPUser:     cfg.SMTPUser,
		SMTPPass:     cfg.SMTPPass,
		SMTPFrom:     cfg.SMTPFrom,
		ResetURLBase: cfg.MailResetURLBase,
	})
	log.Printf("mail provider: %s (configured=%v)", mailer.Name(), mailer.Status().Configured)

	srv := &handlers.Server{
		DB:           pool,
		Redis:        rdb,
		JWTSecret:    []byte(cfg.JWTSecret),
		BackupDir:    cfg.BackupDir,
		LoginLimiter: middleware.NewRateLimiter(10, 10),
		Provider:     prov,
		Mailer:       mailer,
	}
	limiter := middleware.NewRateLimiter(120, 120)
	handler := srv.Router(pool, []byte(cfg.JWTSecret), cfg.AdminWebOrigin, cfg.UserWebOrigin, limiter)

	httpSrv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      handler,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	log.Printf("admin-backend listening on :%s", cfg.Port)
	if err := httpSrv.ListenAndServe(); err != nil {
		log.Fatalf("服务器退出: %v", err)
	}
}

// runMigrations applies ../migrations/*.sql files not yet recorded in the
// schema_migrations table. Idempotent: applied versions are skipped.
// A missing migrations directory is a warning, not a fatal error, because
// the migration set may be supplied by the platform repo separately.
func runMigrations(ctx context.Context, pool *pgxpool.Pool, dir string) error {
	if _, err := pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`); err != nil {
		return fmt.Errorf("创建 schema_migrations 表失败: %w", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		log.Printf("警告: 无法读取迁移目录 %s（%v），跳过迁移；请确认迁移文件已就位", dir, err)
		return nil
	}
	files := []string{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		files = append(files, e.Name())
	}
	sort.Strings(files)
	for _, name := range files {
		var exists bool
		if err := pool.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=$1)`, name).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		sqlBytes, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return fmt.Errorf("读取迁移 %s 失败: %w", name, err)
		}
		if _, err := pool.Exec(ctx, string(sqlBytes)); err != nil {
			return fmt.Errorf("应用迁移 %s 失败: %w", name, err)
		}
		if _, err := pool.Exec(ctx,
			`INSERT INTO schema_migrations (version) VALUES ($1)`, name); err != nil {
			return fmt.Errorf("记录迁移 %s 失败: %w", name, err)
		}
		log.Printf("已应用迁移 %s", name)
	}
	return nil
}

// maybeCreateInitAdmin creates the initial super admin only on first boot
// when admin_users is empty and ADMIN_INIT_EMAIL/PASSWORD are set.
// The password is never printed; only the fixed creation notice is logged.
func maybeCreateInitAdmin(ctx context.Context, pool *pgxpool.Pool, cfg *config.Config) error {
	if strings.TrimSpace(cfg.AdminInitEmail) == "" || cfg.AdminInitPass == "" {
		return nil
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM admin_users`).Scan(&count); err != nil {
		// admin_users table does not exist yet (migrations not applied):
		// do not fail startup for this; migrations will create it and a
		// later restart with the same env will create the admin.
		log.Printf("警告: 无法读取 admin_users（%v），跳过初始管理员创建", err)
		return nil
	}
	if count > 0 {
		return nil
	}
	if len(cfg.AdminInitPass) < 8 {
		return fmt.Errorf("ADMIN_INIT_PASSWORD 至少 8 位")
	}
	hash, err := auth.HashPassword(cfg.AdminInitPass)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx,
		`INSERT INTO admin_users (email, password_hash, role)
		 VALUES ($1,$2,'super_admin')
		 ON CONFLICT (email) DO NOTHING`,
		strings.ToLower(strings.TrimSpace(cfg.AdminInitEmail)), hash)
	if err != nil {
		return err
	}
	log.Printf("已创建初始超级管理员 %s，请立即登录后修改密码",
		strings.ToLower(strings.TrimSpace(cfg.AdminInitEmail)))
	return nil
}
