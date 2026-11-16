package adapters

import "pos/domain"

type MemoryRepository struct {
	book *domain.Gradebook
}

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{book: domain.NewGradebook()}
}

func (r *MemoryRepository) Load() (*domain.Gradebook, error) {
	return r.book, nil
}

func (r *MemoryRepository) Save(book *domain.Gradebook) error {
	r.book = book
	return nil
}
