// Command migrate runs database schema migrations and seeds an admin user.
//
// It uses Ent's schema migration to bring the database up to date with the
// current schema definitions in internal/ent/schema. For production, prefer
// Atlas-versioned migrations generated with:
//
//	atlas migrate diff --to "ent://internal/ent/schema" \
//	  --dev-url "docker://postgres/16/dev?search_path=public" \
//	  --dir "file://migrations"
//
// And then `atlas migrate apply --url $IMAGO_POSTGRES_DSN --dir file://migrations`.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/dramikei/imago/internal/auth"
	"github.com/dramikei/imago/internal/config"
	"github.com/dramikei/imago/internal/ent"
	"github.com/dramikei/imago/internal/ent/user"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
)

func main() {
	cfgPath := flag.String("config", "/etc/imago/config.yaml", "path to config yaml")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, cfg.Postgres.DSN)
	if err != nil {
		log.Fatalf("pgxpool: %v", err)
	}
	defer pool.Close()

	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()

	client := ent.NewClient(ent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	defer client.Close()

	log.Println("migrate: applying schema...")
	if err := client.Schema.Create(ctx); err != nil {
		log.Fatalf("schema.Create: %v", err)
	}
	log.Println("migrate: schema up to date")

	if cfg.Seed.AdminEmail != "" && cfg.Seed.AdminPassword != "" {
		if err := seedAdmin(ctx, client, cfg.Seed.AdminEmail, cfg.Seed.AdminPassword); err != nil {
			log.Fatalf("seed admin: %v", err)
		}
	} else {
		log.Println("migrate: no admin seed configured, skipping")
	}
}

func seedAdmin(ctx context.Context, client *ent.Client, email, password string) error {
	exists, err := client.User.Query().Where(user.RoleEQ(user.RoleAdmin)).Exist(ctx)
	if err != nil {
		return fmt.Errorf("query existing admin: %w", err)
	}
	if exists {
		log.Println("migrate: admin already present, skipping seed")
		return nil
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	u, err := client.User.Create().
		SetEmail(email).
		SetPasswordHash(hash).
		SetRole(user.RoleAdmin).
		Save(ctx)
	if err != nil {
		return fmt.Errorf("create admin: %w", err)
	}
	log.Printf("migrate: seeded admin user %s (id=%s)", u.Email, u.ID)
	return nil
}
