package domain

import (
	"errors"

	"google.golang.org/grpc/codes"
)

var (
	ErrNotFound          = errors.New("not found")
	ErrAlreadyExists     = errors.New("already exists")
	ErrNotMember         = errors.New("not a member of this organization")
	ErrNotActive         = errors.New("membership is not active")
	ErrPermissionDenied  = errors.New("permission denied")
	ErrInvalidArgument   = errors.New("invalid argument")
	ErrConflict          = errors.New("concurrent modification conflict")
	ErrUnknownPermission = errors.New("unknown permission code")
)

type DomainError struct {
	Err  error
	Code codes.Code // gRPC code
}

func NewDomainError(err error, code codes.Code) DomainError {
	return DomainError{Err: err, Code: code}
}

func (e DomainError) Error() string {
	return e.Err.Error()
}

func (e DomainError) Unwrap() error {
	return e.Err
}
