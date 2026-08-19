package service

import (
	"context"
	"errors"
	"testing"

	"load-testing-lab/internal/model"
	"load-testing-lab/internal/repository"
)

type stubOrderCreator struct {
	result model.OrderResult
	err    error
	calls  int
}

func (s *stubOrderCreator) Create(context.Context, model.CreateOrderInput) (model.OrderResult, error) {
	s.calls++
	return s.result, s.err
}

func TestOrderServiceCreateRejectsInvalidQuantity(t *testing.T) {
	t.Parallel()

	repositoryStub := &stubOrderCreator{}
	service := NewOrderService(repositoryStub)

	_, err := service.Create(context.Background(), model.CreateOrderInput{ProductID: 1, Quantity: 0})
	if !errors.Is(err, ErrInvalidQuantity) {
		t.Fatalf("Create() error = %v, want %v", err, ErrInvalidQuantity)
	}
	if repositoryStub.calls != 0 {
		t.Fatalf("repository calls = %d, want 0", repositoryStub.calls)
	}
}

func TestOrderServiceCreateReturnsInsufficientStock(t *testing.T) {
	t.Parallel()

	repositoryStub := &stubOrderCreator{err: repository.ErrInsufficientStock}
	service := NewOrderService(repositoryStub)

	_, err := service.Create(context.Background(), model.CreateOrderInput{ProductID: 1, Quantity: 2})
	if !errors.Is(err, repository.ErrInsufficientStock) {
		t.Fatalf("Create() error = %v, want %v", err, repository.ErrInsufficientStock)
	}
	if repositoryStub.calls != 1 {
		t.Fatalf("repository calls = %d, want 1", repositoryStub.calls)
	}
}

func TestOrderServiceCreateReturnsProductNotFound(t *testing.T) {
	t.Parallel()

	repositoryStub := &stubOrderCreator{err: repository.ErrProductNotFound}
	service := NewOrderService(repositoryStub)

	_, err := service.Create(context.Background(), model.CreateOrderInput{ProductID: 999, Quantity: 1})
	if !errors.Is(err, repository.ErrProductNotFound) {
		t.Fatalf("Create() error = %v, want %v", err, repository.ErrProductNotFound)
	}
	if repositoryStub.calls != 1 {
		t.Fatalf("repository calls = %d, want 1", repositoryStub.calls)
	}
}
