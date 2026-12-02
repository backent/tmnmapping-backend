package mocks

import (
	"context"
	"database/sql"

	"github.com/malikabdulaziz/tmn-backend/models"
	"github.com/stretchr/testify/mock"
)

// MockRepositoryIndustry implements repositories/industry.RepositoryIndustryInterface
type MockRepositoryIndustry struct {
	mock.Mock
}

func (m *MockRepositoryIndustry) Create(ctx context.Context, tx *sql.Tx, industry models.Industry) (models.Industry, error) {
	args := m.Called(ctx, tx, industry)
	return args.Get(0).(models.Industry), args.Error(1)
}

func (m *MockRepositoryIndustry) FindAll(ctx context.Context, tx *sql.Tx, take int, skip int, search string, status string) ([]models.Industry, error) {
	args := m.Called(ctx, tx, take, skip, search, status)
	return args.Get(0).([]models.Industry), args.Error(1)
}

func (m *MockRepositoryIndustry) CountAll(ctx context.Context, tx *sql.Tx, search string, status string) (int, error) {
	args := m.Called(ctx, tx, search, status)
	return args.Int(0), args.Error(1)
}

func (m *MockRepositoryIndustry) FindById(ctx context.Context, tx *sql.Tx, id int) (models.Industry, error) {
	args := m.Called(ctx, tx, id)
	return args.Get(0).(models.Industry), args.Error(1)
}

func (m *MockRepositoryIndustry) FindByName(ctx context.Context, tx *sql.Tx, name string) (models.Industry, error) {
	args := m.Called(ctx, tx, name)
	return args.Get(0).(models.Industry), args.Error(1)
}

func (m *MockRepositoryIndustry) Update(ctx context.Context, tx *sql.Tx, industry models.Industry) (models.Industry, error) {
	args := m.Called(ctx, tx, industry)
	return args.Get(0).(models.Industry), args.Error(1)
}

func (m *MockRepositoryIndustry) Delete(ctx context.Context, tx *sql.Tx, id int) error {
	args := m.Called(ctx, tx, id)
	return args.Error(0)
}
