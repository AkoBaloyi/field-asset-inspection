package main

import (
	"database/sql"
	"fmt"
	"os"

	_ "github.com/lib/pq"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Println("Usage: go run run_sql.go <database_url> <sql_file>")
		os.Exit(1)
	}

	dbURL := os.Args[1]
	sqlFile := os.Args[2]

	content, err := os.ReadFile(sqlFile)
	if err != nil {
		fmt.Printf("Error reading SQL file: %v\n", err)
		os.Exit(1)
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		fmt.Printf("Error connecting to database: %v\n", err)
		os.Exit(1)
	}
	defer db.Close()

	_, err = db.Exec(string(content))
	if err != nil {
		fmt.Printf("Error executing SQL: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("SQL executed successfully!")
}
