package orders

import (
	"context"
	repo "ecom/api/internal/adapters/postgresql/sqlc"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrProductNotFound   = errors.New("Product not found")
	ErrProductNotInStock = errors.New("Product has no enough stock")
)

type service struct {
	repo *repo.Queries
	db   *pgxpool.Pool
}

func NewService(repo *repo.Queries, db *pgxpool.Pool) Service {
	return &service{
		repo: repo,
		db:   db,
	}
}

func (s *service) PlaceOrder(ctx context.Context, tempOrder createOrderParams) (repo.Order, error) {
	// validate payload
	if tempOrder.CustomerId == 0 {
		return repo.Order{}, fmt.Errorf("Customer ID is required")
	}
	if len(tempOrder.Items) == 0 {
		return repo.Order{}, fmt.Errorf("At least one item is required")
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return repo.Order{}, err
	}

	defer tx.Rollback(ctx)

	qtx := s.repo.WithTx(tx)

	// create an order
	order, err := qtx.CreateOrder(ctx, tempOrder.CustomerId)

	if err != nil {
		return repo.Order{}, err
	}

	// look for product if exists
	for _, item := range tempOrder.Items {
		product, err := qtx.FindProductByID(ctx, item.ProductId)

		if err != nil {
			return repo.Order{}, ErrProductNotFound
		}

		product, err = qtx.DecrementProductStock(ctx, repo.DecrementProductStockParams{
			Quantity: item.Quantity,
			ID:       item.ProductId,
		})

		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return repo.Order{}, ErrProductNotInStock
			}
			return repo.Order{}, err
		}

		_, err = qtx.CreateOrderItem(ctx, repo.CreateOrderItemParams{
			OrderID:      order.ID,
			ProductID:    item.ProductId,
			Quantity:     item.Quantity,
			PriceInCents: product.PriceInCents,
		})

		if err != nil {
			return repo.Order{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return repo.Order{}, err
	}

	return order, nil
}
