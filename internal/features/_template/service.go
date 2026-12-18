package __name__

import (
	"context"
	"fmt"

	"github.com/raipod/lemma/internal/db"
	"github.com/raipod/lemma/internal/platform/postgres"
	rediscache "github.com/raipod/lemma/internal/platform/redis"
)

// Service holds the __name__ business logic.
type Service struct {
	q     db.Querier
	cache *rediscache.Cache[db.__Entity__]
}

// NewService wires a Service.
func NewService(q db.Querier, cache *rediscache.Cache[db.__Entity__]) *Service {
	return &Service{q: q, cache: cache}
}

// Create inserts an item.
func (s *Service) Create(ctx context.Context, name string) (db.__Entity__, error) {
	it, err := s.q.Create__Entity__(ctx, name)
	if err != nil {
		return db.__Entity__{}, fmt.Errorf("create __name__ item: %w", err)
	}
	return it, nil
}

// Get returns an item, preferring the cache.
func (s *Service) Get(ctx context.Context, id int64) (db.__Entity__, error) {
	return s.cache.GetOrLoad(ctx, itemKey(id), func(ctx context.Context) (db.__Entity__, error) {
		it, err := s.q.Get__Entity__(ctx, id)
		if postgres.IsNotFound(err) {
			return db.__Entity__{}, fmt.Errorf("get __name__ item %d: %w", id, ErrNotFound)
		}
		if err != nil {
			return db.__Entity__{}, fmt.Errorf("get __name__ item %d: %w", id, err)
		}
		return it, nil
	})
}

// Delete removes an item.
func (s *Service) Delete(ctx context.Context, id int64) error {
	n, err := s.q.Delete__Entity__(ctx, id)
	if err != nil {
		return fmt.Errorf("delete __name__ item %d: %w", id, err)
	}
	if n == 0 {
		return fmt.Errorf("delete __name__ item %d: %w", id, ErrNotFound)
	}
	s.cache.Invalidate(ctx, itemKey(id))
	return nil
}
