package identitylink

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	identityv1 "github.com/JiffyCRM/membership/api/identity/v1"
)

const requestTimeout = 5 * time.Second

var ErrNotFound = errors.New("identity not found")

type Client struct {
	conn   *grpc.ClientConn
	client identityv1.IdentityServiceClient
}

func New(addr string) (*Client, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("create identity-link client: %w", err)
	}
	return &Client{
		conn:   conn,
		client: identityv1.NewIdentityServiceClient(conn),
	}, nil
}

func (c *Client) Close() error {
	return c.conn.Close()
}

// FindByEmail resolves a plaintext email to an internal user ID. The caller
// must not persist or log the email after this call. identity-link requires
// x-user-id metadata on this RPC, so the caller's incoming metadata is
// forwarded as outgoing metadata (not sent automatically).
func (c *Client) FindByEmail(ctx context.Context, email string) (uuid.UUID, error) {
	callCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		callCtx = metadata.NewOutgoingContext(callCtx, md)
	}

	resp, err := c.client.FindByEmail(callCtx, &identityv1.FindByEmailRequest{Email: email})
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return uuid.Nil, ErrNotFound
		}
		return uuid.Nil, fmt.Errorf("identity-link FindByEmail: %w", err)
	}

	userID, err := uuid.Parse(resp.GetId())
	if err != nil || userID == uuid.Nil {
		return uuid.Nil, fmt.Errorf("identity-link FindByEmail returned an invalid user id")
	}
	return userID, nil
}
