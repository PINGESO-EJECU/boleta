package config

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestConnectDB(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL no está definida")
	}

	ConnectDB()

	if DB == nil {
		t.Fatal("DB no debería ser nil después de ConnectDB()")
	}

	t.Cleanup(func() {
		_ = DB.Close()
		DB = nil
	})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := DB.PingContext(ctx); err != nil {
		t.Fatalf("no se pudo conectar a PostgreSQL: %v", err)
	}
}
