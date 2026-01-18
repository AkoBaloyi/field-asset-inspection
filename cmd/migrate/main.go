package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"
)

func main() {
	// Get DATABASE_URL from environment
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL environment variable is required")
	}

	// Connect to database
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	// Create postgres driver instance
	driver, err := postgres.WithInstance(db, &postgres.Config{})
	if err != nil {
		log.Fatalf("Failed to create postgres driver: %v", err)
	}

	// Create migrate instance
	m, err := migrate.NewWithDatabaseInstance(
		"file://migrations",
		"postgres",
		driver,
	)
	if err != nil {
		log.Fatalf("Failed to create migrate instance: %v", err)
	}

	// Run migrations
	fmt.Println("Running migrations...")
	if err := m.Up(); err != nil && err != migrate.ErrNoChange {
		log.Fatalf("Migration failed: %v", err)
	}

	version, dirty, err := m.Version()
	if err != nil && err != migrate.ErrNilVersion {
		log.Fatalf("Failed to get version: %v", err)
	}

	fmt.Printf("✅ Migrations complete! Current version: %d (dirty: %v)\n", version, dirty)

	// Seed test data
	fmt.Println("\n🌱 Seeding test data...")
	
	// Generate proper bcrypt hash for test123
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("test123"), bcrypt.DefaultCost)
	if err != nil {
		log.Fatalf("Failed to generate password hash: %v", err)
	}
	hashStr := string(passwordHash)
	
	seedSQL := fmt.Sprintf(`
-- Create admin user (password: test123)
INSERT INTO users (id, email, password_hash, role, is_active, created_at, updated_at)
VALUES (
    gen_random_uuid(),
    'admin@test.com',
    '%s',
    'ADMIN',
    true,
    NOW(),
    NOW()
) ON CONFLICT (email) DO UPDATE SET password_hash = EXCLUDED.password_hash;

-- Create test technician (password: test123)
INSERT INTO users (id, email, password_hash, role, is_active, created_at, updated_at)
VALUES (
    gen_random_uuid(),
    'tech@test.com',
    '%s',
    'TECHNICIAN',
    true,
    NOW(),
    NOW()
) ON CONFLICT (email) DO UPDATE SET password_hash = EXCLUDED.password_hash;

-- Create sample assets
INSERT INTO assets (id, serial_number, name, location_lat, location_lng, criticality, is_active, created_at, updated_at)
VALUES 
    (gen_random_uuid(), 'PUMP-001', 'Main Water Pump', 40.7128, -74.0060, 'HIGH', true, NOW(), NOW()),
    (gen_random_uuid(), 'VALVE-042', 'Control Valve 42', 40.7580, -73.9855, 'MEDIUM', true, NOW(), NOW()),
    (gen_random_uuid(), 'TANK-003', 'Storage Tank 3', 40.7489, -73.9680, 'CRITICAL', true, NOW(), NOW())
ON CONFLICT (serial_number) DO NOTHING;
`, hashStr, hashStr)

	if _, err := db.Exec(seedSQL); err != nil {
		log.Fatalf("Failed to seed data: %v", err)
	}

	// Verify
	var userCount, assetCount int
	db.QueryRow("SELECT count(*) FROM users").Scan(&userCount)
	db.QueryRow("SELECT count(*) FROM assets").Scan(&assetCount)

	fmt.Printf("✅ Seed complete! Users: %d, Assets: %d\n", userCount, assetCount)
	fmt.Println("\n🎉 Setup complete!")
	fmt.Println("\nTest credentials:")
	fmt.Println("  Admin:      admin@test.com / test123")
	fmt.Println("  Technician: tech@test.com / test123")
}
