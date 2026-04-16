package server

import (
	"testing"
	"time"
)

func TestConfigValidateAppliesDefaults(t *testing.T) {
	cfg := &Config{
		Database: DatabaseConfig{URL: "postgres://localhost/test"},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.Server.Host != "0.0.0.0" {
		t.Errorf("Host default: got %q", cfg.Server.Host)
	}
	if cfg.Server.Port != 8080 {
		t.Errorf("Port default: got %d", cfg.Server.Port)
	}
	if cfg.Server.ShutdownTimeout != 15*time.Second {
		t.Errorf("ShutdownTimeout default: got %s", cfg.Server.ShutdownTimeout)
	}
}

func TestConfigValidateRequiresDatabaseURL(t *testing.T) {
	cfg := &Config{}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for empty database.url, got nil")
	}
}

func TestConfigValidatePreservesExplicitValues(t *testing.T) {
	cfg := &Config{
		Server: ServerConfig{
			Host:            "127.0.0.1",
			Port:            9090,
			ShutdownTimeout: 5 * time.Second,
		},
		Database: DatabaseConfig{URL: "postgres://localhost/test"},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.Server.Host != "127.0.0.1" || cfg.Server.Port != 9090 || cfg.Server.ShutdownTimeout != 5*time.Second {
		t.Errorf("Validate clobbered explicit values: %+v", cfg.Server)
	}
}
