package main

import (
	"database/sql"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/dialektov/go-x5/hw14/internal/store"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	up := flag.Bool("up", false, "apply migrations")
	down := flag.Bool("down", false, "roll back one migration")
	flag.Parse()
	if !*up && !*down {
		fmt.Println("usage: go run ./cmd/migrate -up | -down")
		os.Exit(2)
	}

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	if *up {
		err = store.Up(db)
	} else {
		err = store.Down(db)
	}
	if err != nil {
		log.Fatal(err)
	}
}
