package app

import "pos/domain"

type Repository interface {
	Load() (*domain.Gradebook, error)
	Save(*domain.Gradebook) error
}
