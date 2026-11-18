package auth

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func invoke(t *testing.T, ctx context.Context, method string) (uuid.UUID, error) {
	t.Helper()

	interceptor := UnaryServerInterceptor()
	var captured uuid.UUID
	_, err := interceptor(ctx, nil, &grpc.UnaryServerInfo{FullMethod: method},
		func(ctx context.Context, _ any) (any, error) {
			userID, _ := UserIDFromContext(ctx)
			captured = userID
			return nil, nil
		})
	return captured, err
}

func TestInterceptorExtractsUserID(t *testing.T) {
	expected := uuid.MustParse("0192f9a0-1111-7abc-8def-0123456789ab")
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(MetadataKey, expected.String()))

	got, err := invoke(t, ctx, "/membership.v1.MembershipService/GetOrganization")
	if err != nil {
		t.Fatalf("interceptor error = %v", err)
	}
	if got != expected {
		t.Fatalf("user id = %s, want %s", got, expected)
	}
}

func TestInterceptorRejectsMissingOrInvalidMetadata(t *testing.T) {
	tests := []struct {
		name string
		ctx  context.Context
	}{
		{name: "missing metadata", ctx: context.Background()},
		{name: "empty value", ctx: metadata.NewIncomingContext(context.Background(), metadata.Pairs(MetadataKey, ""))},
		{name: "invalid uuid", ctx: metadata.NewIncomingContext(context.Background(), metadata.Pairs(MetadataKey, "not-a-uuid"))},
		{name: "duplicate values", ctx: metadata.NewIncomingContext(context.Background(), metadata.Pairs(MetadataKey, uuid.NewString(), MetadataKey, uuid.NewString()))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := invoke(t, tt.ctx, "/membership.v1.MembershipService/GetOrganization")
			if status.Code(err) != codes.Unauthenticated {
				t.Fatalf("status code = %s, want Unauthenticated (error: %v)", status.Code(err), err)
			}
		})
	}
}

func TestInterceptorAllowsHealthChecksWithoutUser(t *testing.T) {
	if _, err := invoke(t, context.Background(), "/grpc.health.v1.Health/Check"); err != nil {
		t.Fatalf("health check interceptor error = %v", err)
	}
}
