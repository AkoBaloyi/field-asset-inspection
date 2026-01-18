package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"

	_ "github.com/lib/pq"
)

func main() {
	// Get DATABASE_URL from Railway
	cmd := exec.Command("railway", "variables")
	output, err := cmd.CombinedOutput()
	if err != nil {
		log.Fatalf("Failed to get Railway variables: %v", err)
	}

	// Parse DATABASE_URL from output
	lines := strings.Split(string(output), "\n")
	var dbURL string
	for i, line := range lines {
		if strings.Contains(line, "DATABASE_URL") {
			// The URL is typically on the next few lines
			if i+1 < len(lines) {
				dbURL = extractURL(lines[i : i+5])
				break
			}
		}
	}

	if dbURL == "" {
		log.Fatal("Could not find DATABASE_URL in Railway variables")
	}

	fmt.Printf("Found DATABASE_URL: %s...\n", dbURL[:30])

	// Run migrations using Railway's connection
	fmt.Println("Running migrations via Railway...")
	migrateCmd := exec.Command("railway", "run", "migrate", "-path", "./migrations", "-database", dbURL, "up")
	migrateCmd.Stdout = os.Stdout
	migrateCmd.Stderr = os.Stderr
	
	if err := migrateCmd.Run(); err != nil {
		log.Fatalf("Migration failed: %v", err)
	}

	fmt.Println("✅ Migrations complete!")
}

func extractURL(lines []string) string {
	var parts []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "│") {
			// Extract content between │ symbols
			fields := strings.Split(line, "│")
			if len(fields) >= 2 {
				content := strings.TrimSpace(fields[len(fields)-2])
				if content != "" && content != "DATABASE_URL" {
					parts = append(parts, content)
				}
			}
		}
	}
	return strings.Join(parts, "")
}
