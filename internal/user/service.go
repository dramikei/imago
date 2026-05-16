package user

import (
	"context"
	"errors"
	"fmt"

	"github.com/dramikei/imago/internal/auth"
	"github.com/dramikei/imago/internal/ent"
	entuser "github.com/dramikei/imago/internal/ent/user"
	"github.com/google/uuid"
)

var (
	ErrEmailTaken   = errors.New("email already registered")
	ErrInvalidLogin = errors.New("invalid email or password")
	ErrNotFound     = errors.New("user not found")
)

type Service struct {
	client *ent.Client
}

func NewService(client *ent.Client) *Service {
	return &Service{client: client}
}

func (s *Service) Signup(ctx context.Context, email, password string) (*ent.User, error) {
	exists, err := s.client.User.Query().Where(entuser.EmailEQ(email)).Exist(ctx)
	if err != nil {
		return nil, fmt.Errorf("query: %w", err)
	}
	if exists {
		return nil, ErrEmailTaken
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}
	u, err := s.client.User.Create().
		SetEmail(email).
		SetPasswordHash(hash).
		SetRole(entuser.RoleFree).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("create: %w", err)
	}
	return u, nil
}

func (s *Service) Authenticate(ctx context.Context, email, password string) (*ent.User, error) {
	u, err := s.client.User.Query().Where(entuser.EmailEQ(email)).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, ErrInvalidLogin
	}
	if err != nil {
		return nil, err
	}
	if err := auth.VerifyPassword(u.PasswordHash, password); err != nil {
		return nil, ErrInvalidLogin
	}
	return u, nil
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (*ent.User, error) {
	u, err := s.client.User.Get(ctx, id)
	if ent.IsNotFound(err) {
		return nil, ErrNotFound
	}
	return u, err
}

func (s *Service) List(ctx context.Context) ([]*ent.User, error) {
	return s.client.User.Query().Order(ent.Asc(entuser.FieldCreatedAt)).All(ctx)
}

func (s *Service) ChangeRole(ctx context.Context, id uuid.UUID, role auth.Role) (*ent.User, error) {
	entRole, err := mapRoleToEnt(role)
	if err != nil {
		return nil, err
	}
	u, err := s.client.User.UpdateOneID(id).SetRole(entRole).Save(ctx)
	if ent.IsNotFound(err) {
		return nil, ErrNotFound
	}
	return u, err
}

func mapRoleToEnt(r auth.Role) (entuser.Role, error) {
	switch r {
	case auth.RoleFree:
		return entuser.RoleFree, nil
	case auth.RolePaid:
		return entuser.RolePaid, nil
	case auth.RoleAdmin:
		return entuser.RoleAdmin, nil
	}
	return "", auth.ErrInvalidRole
}

// EntRoleToAuth converts ent's generated role enum to our auth.Role.
func EntRoleToAuth(r entuser.Role) auth.Role {
	return auth.Role(r)
}
