package mocks

import (
	"context"
	"database/sql"

	"github.com/malikabdulaziz/tmn-backend/models"
	"github.com/stretchr/testify/mock"
)

// MockRepositoryChangeHistory implements repositories/changehistory.RepositoryChangeHistoryInterface
type MockRepositoryChangeHistory struct {
	mock.Mock
}

func (m *MockRepositoryChangeHistory) CreateImportBatch(ctx context.Context, tx *sql.Tx, batch models.ImportBatch) error {
	args := m.Called(ctx, tx, batch)
	return args.Error(0)
}

func (m *MockRepositoryChangeHistory) RecordBuildingPriceChanges(ctx context.Context, tx *sql.Tx, changes []models.BuildingPriceChange) error {
	args := m.Called(ctx, tx, changes)
	return args.Error(0)
}

func (m *MockRepositoryChangeHistory) RecordSalesPackageChanges(ctx context.Context, tx *sql.Tx, changes []models.SalesPackageChange) error {
	args := m.Called(ctx, tx, changes)
	return args.Error(0)
}

func (m *MockRepositoryChangeHistory) FindBuildingPriceChanges(ctx context.Context, tx *sql.Tx, buildingId int, take int, skip int) ([]models.BuildingPriceChange, error) {
	args := m.Called(ctx, tx, buildingId, take, skip)
	return args.Get(0).([]models.BuildingPriceChange), args.Error(1)
}

func (m *MockRepositoryChangeHistory) CountBuildingPriceChangeEntries(ctx context.Context, tx *sql.Tx, buildingId int) (int, error) {
	args := m.Called(ctx, tx, buildingId)
	return args.Int(0), args.Error(1)
}

func (m *MockRepositoryChangeHistory) FindSalesPackageChanges(ctx context.Context, tx *sql.Tx, salesPackageId int, take int, skip int) ([]models.SalesPackageChange, error) {
	args := m.Called(ctx, tx, salesPackageId, take, skip)
	return args.Get(0).([]models.SalesPackageChange), args.Error(1)
}

func (m *MockRepositoryChangeHistory) CountSalesPackageChangeEntries(ctx context.Context, tx *sql.Tx, salesPackageId int) (int, error) {
	args := m.Called(ctx, tx, salesPackageId)
	return args.Int(0), args.Error(1)
}

// Captured returns every slice of rows passed to RecordSalesPackageChanges, in call
// order, so a test can assert on what history a save wrote.
func (m *MockRepositoryChangeHistory) CapturedPackageChanges() [][]models.SalesPackageChange {
	var out [][]models.SalesPackageChange
	for _, call := range m.Calls {
		if call.Method == "RecordSalesPackageChanges" {
			out = append(out, call.Arguments.Get(2).([]models.SalesPackageChange))
		}
	}

	return out
}

// CapturedPriceChanges is CapturedPackageChanges for building prices.
func (m *MockRepositoryChangeHistory) CapturedPriceChanges() [][]models.BuildingPriceChange {
	var out [][]models.BuildingPriceChange
	for _, call := range m.Calls {
		if call.Method == "RecordBuildingPriceChanges" {
			out = append(out, call.Arguments.Get(2).([]models.BuildingPriceChange))
		}
	}

	return out
}

// CapturedBatches returns every import batch written, in call order.
func (m *MockRepositoryChangeHistory) CapturedBatches() []models.ImportBatch {
	var out []models.ImportBatch
	for _, call := range m.Calls {
		if call.Method == "CreateImportBatch" {
			out = append(out, call.Arguments.Get(2).(models.ImportBatch))
		}
	}

	return out
}
