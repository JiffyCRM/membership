package store_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/JiffyCRM/membership/internal/migrate"
	"github.com/JiffyCRM/membership/internal/store"
)

func setupTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	var dsn string

	if envDSN := os.Getenv("TEST_DATABASE_URL"); envDSN != "" {
		dsn = envDSN
	} else {
		container, err := tcpostgres.Run(ctx, "postgres:16-alpine",
			tcpostgres.WithDatabase("membership"),
			tcpostgres.WithUsername("membership"),
			tcpostgres.WithPassword("membership"),
		)
		if err != nil {
			t.Skipf("Docker is not available for integration tests: %v", err)
		}
		t.Cleanup(func() {
			_ = container.Terminate(context.Background())
		})

		dsn, err = container.ConnectionString(ctx, "sslmode=disable")
		if err != nil {
			t.Fatalf("get container connection string: %v", err)
		}
	}

	poolConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse database config: %v", err)
	}
	poolConfig.MaxConns = 25

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		t.Fatalf("create database pool: %v", err)
	}
	t.Cleanup(pool.Close)

	deadline := time.Now().Add(45 * time.Second)
	for {
		pingCtx, pingCancel := context.WithTimeout(ctx, 2*time.Second)
		err = pool.Ping(pingCtx)
		pingCancel()
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("database did not become ready: %v", err)
		}
		time.Sleep(250 * time.Millisecond)
	}

	if _, err := migrate.RunUp(ctx, pool); err != nil {
		t.Fatalf("run migrations: %v", err)
	}

	return pool
}

func truncate(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `
		TRUNCATE organization_invitation_role, organization_invitation, user_role,
		         role, organization_member, organization CASCADE
	`); err != nil {
		t.Fatalf("truncate tables: %v", err)
	}
}

func createOrganization(t *testing.T, st *store.Postgres, creatorID uuid.UUID) store.Organization {
	t.Helper()
	org, err := st.CreateOrganization(context.Background(), store.CreateOrganizationInput{
		ID:        uuid.New(),
		Name:      "Acme",
		Slug:      "acme-" + uuid.NewString()[:8],
		CreatorID: creatorID,
	})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	return org
}

func inviteAndAccept(t *testing.T, st *store.Postgres, orgID, targetID uuid.UUID, roleIDs []uuid.UUID, emailTag string) store.Member {
	t.Helper()
	invitation, err := st.CreateInvitation(context.Background(), store.CreateInvitationInput{
		ID:                uuid.New(),
		OrganizationID:    orgID,
		EmailHash:         []byte("hash-" + emailTag),
		InvitedInternalID: &targetID,
		InvitedBy:         uuid.New(),
		TokenHash:         []byte("token-" + emailTag),
		ExpiresAt:         time.Now().Add(time.Hour),
		RoleIDs:           roleIDs,
	})
	if err != nil {
		t.Fatalf("CreateInvitation() error = %v", err)
	}
	member, err := st.AcceptInvitation(context.Background(), invitation.ID, targetID)
	if err != nil {
		t.Fatalf("AcceptInvitation() error = %v", err)
	}
	return member
}
