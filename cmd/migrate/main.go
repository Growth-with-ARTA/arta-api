// Command migrate applies the embedded SQL migrations.
//
//	migrate up              apply everything pending
//	migrate down            roll back one step
//	migrate version         print the applied version
//	migrate force VERSION   clear a dirty state after fixing the database
package main

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/golang-migrate/migrate/v4"
	pgxmigrate "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"

	"arta-api/migrations"
)

var errUsage = errors.New("usage: migrate up | down | version | force VERSION")

func main() {
	_ = godotenv.Load()
	if err := run(os.Getenv("DATABASE_URL"), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run(databaseURL string, args []string) (err error) {
	if databaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	if len(args) == 0 {
		return errUsage
	}

	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return err
	}
	driver, err := pgxmigrate.WithInstance(db, &pgxmigrate.Config{})
	if err != nil {
		_ = db.Close()
		return fmt.Errorf("connect: %w", err)
	}
	source, err := iofs.New(migrations.FS, ".")
	if err != nil {
		_ = driver.Close()
		return err
	}
	m, err := migrate.NewWithInstance("iofs", source, "pgx5", driver)
	if err != nil {
		_ = driver.Close()
		return err
	}
	defer func() {
		sourceErr, dbErr := m.Close()
		err = errors.Join(err, sourceErr, dbErr)
	}()

	switch args[0] {
	case "up":
		err = m.Up()
	case "down":
		err = m.Steps(-1)
	case "version":
	case "force":
		if len(args) != 2 {
			return errUsage
		}
		version, convErr := strconv.Atoi(args[1])
		if convErr != nil {
			return errUsage
		}
		err = m.Force(version)
	default:
		return errUsage
	}
	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}

	version, dirty, err := m.Version()
	if errors.Is(err, migrate.ErrNilVersion) {
		version, err = 0, nil
	}
	if err != nil {
		return err
	}
	fmt.Printf("version=%d dirty=%t\n", version, dirty)
	return nil
}
