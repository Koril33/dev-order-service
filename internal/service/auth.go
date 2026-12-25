package service

import (
	"context"
	"errors"

	"golang.org/x/crypto/bcrypt"
)

var ErrInvalidCredential = errors.New("用户名或密码错误")

func (s *Service) Login(ctx context.Context, username, password string) (int64, error) {
	id, hash, err := s.Store.FindUserByUsername(ctx, username)
	if err != nil {
		return 0, ErrInvalidCredential
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return 0, ErrInvalidCredential
	}
	return id, nil
}

func (s *Service) Register(ctx context.Context, username, password string) (int64, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return 0, err
	}
	return s.Store.CreateUser(ctx, username, string(hash), 1000)
}
