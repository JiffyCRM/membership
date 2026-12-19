package config

import (
	"strings"
	"testing"
)

func TestLoadRequiresDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("INVITATION_HMAC_SECRET", strings.Repeat("s", 32))

	if _, err := Load(); err == nil {
		t.Fatal("Load() accepted a missing DATABASE_URL")
	}
}

func TestLoadRequiresLongSecret(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("INVITATION_HMAC_SECRET", "too-short")

	if _, err := Load(); err == nil {
		t.Fatal("Load() accepted a short INVITATION_HMAC_SECRET")
	}
}

func TestLoadDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("INVITATION_HMAC_SECRET", strings.Repeat("s", 32))
	t.Setenv("IDENTITY_LINK_ADDR", "")
	t.Setenv("LOG_ADDR", "")
	t.Setenv("GRPC_PORT", "")
	t.Setenv("LOG_LEVEL", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.GRPCPort != defaultGRPCPort {
		t.Fatalf("GRPCPort = %d, want %d", cfg.GRPCPort, defaultGRPCPort)
	}
	if cfg.IdentityLinkAddr != defaultIdentityLink {
		t.Fatalf("IdentityLinkAddr = %q, want %q", cfg.IdentityLinkAddr, defaultIdentityLink)
	}
	if cfg.LogAddr != defaultLogAddr {
		t.Fatalf("LogAddr = %q, want %q", cfg.LogAddr, defaultLogAddr)
	}
	if len(cfg.InvitationHMACSecret) != 32 {
		t.Fatalf("secret length = %d, want 32", len(cfg.InvitationHMACSecret))
	}
	if strings.Contains(cfg.String(), "postgres://example") {
		t.Fatal("Config.String() leaked the database URL")
	}
}

func TestLoadCustomValues(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("INVITATION_HMAC_SECRET", strings.Repeat("s", 32))
	t.Setenv("IDENTITY_LINK_ADDR", "identity-link:50051")
	t.Setenv("LOG_ADDR", "log:50056")
	t.Setenv("GRPC_PORT", "7000")
	t.Setenv("LOG_LEVEL", "debug")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.GRPCPort != 7000 {
		t.Fatalf("GRPCPort = %d, want 7000", cfg.GRPCPort)
	}
	if cfg.IdentityLinkAddr != "identity-link:50051" {
		t.Fatalf("IdentityLinkAddr = %q", cfg.IdentityLinkAddr)
	}
	if cfg.LogAddr != "log:50056" {
		t.Fatalf("LogAddr = %q", cfg.LogAddr)
	}
}

func TestLoadRejectsInvalidPort(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("INVITATION_HMAC_SECRET", strings.Repeat("s", 32))
	t.Setenv("GRPC_PORT", "70000")

	if _, err := Load(); err == nil {
		t.Fatal("Load() accepted an invalid GRPC_PORT")
	}
}

func TestLoadRejectsInvalidLogLevel(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("INVITATION_HMAC_SECRET", strings.Repeat("s", 32))
	t.Setenv("LOG_LEVEL", "verbose")

	if _, err := Load(); err == nil {
		t.Fatal("Load() accepted an invalid LOG_LEVEL")
	}
}
