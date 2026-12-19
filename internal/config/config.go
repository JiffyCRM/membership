package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
)

const (
	defaultGRPCPort     = 50052
	defaultIdentityLink = "localhost:50051"
	defaultLogAddr      = "localhost:50056"
	minSecretLength     = 32
)

type Config struct {
	DatabaseURL          string
	InvitationHMACSecret []byte
	IdentityLinkAddr     string
	LogAddr              string
	GRPCPort             int
	LogLevel             slog.Level
}

func Load() (Config, error) {
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	secret := os.Getenv("INVITATION_HMAC_SECRET")
	if len(secret) < minSecretLength {
		return Config{}, fmt.Errorf("INVITATION_HMAC_SECRET is required and must be at least %d bytes", minSecretLength)
	}

	identityLinkAddr := strings.TrimSpace(os.Getenv("IDENTITY_LINK_ADDR"))
	if identityLinkAddr == "" {
		identityLinkAddr = defaultIdentityLink
	}

	logAddr := strings.TrimSpace(os.Getenv("LOG_ADDR"))
	if logAddr == "" {
		logAddr = defaultLogAddr
	}

	port := defaultGRPCPort
	if rawPort := strings.TrimSpace(os.Getenv("GRPC_PORT")); rawPort != "" {
		parsed, err := strconv.Atoi(rawPort)
		if err != nil || parsed < 1 || parsed > 65535 {
			return Config{}, fmt.Errorf("GRPC_PORT must be a valid TCP port")
		}
		port = parsed
	}

	level, err := parseLogLevel(os.Getenv("LOG_LEVEL"))
	if err != nil {
		return Config{}, err
	}

	return Config{
		DatabaseURL:          databaseURL,
		InvitationHMACSecret: []byte(secret),
		IdentityLinkAddr:     identityLinkAddr,
		LogAddr:              logAddr,
		GRPCPort:             port,
		LogLevel:             level,
	}, nil
}

func (c Config) String() string {
	return fmt.Sprintf(
		"Config{DatabaseURL:<redacted>, InvitationHMACSecret:<redacted>, IdentityLinkAddr:%s, LogAddr:%s, GRPCPort:%d, LogLevel:%s}",
		c.IdentityLinkAddr,
		c.LogAddr,
		c.GRPCPort,
		c.LogLevel,
	)
}

func parseLogLevel(raw string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "info":
		return slog.LevelInfo, nil
	case "debug":
		return slog.LevelDebug, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return slog.LevelInfo, fmt.Errorf("LOG_LEVEL must be one of debug, info, warn, error")
	}
}
