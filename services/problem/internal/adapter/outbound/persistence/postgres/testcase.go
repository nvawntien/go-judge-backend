package postgres

import (
	"context"
	"errors"
	"time"

	"go-judge-system/pkg/schema"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/entity"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type TestCaseDAO struct {
	ID           int64     `gorm:"primaryKey;autoIncrement"`
	ProblemID    int64     `gorm:"uniqueIndex;not null"`
	ZipObjectKey string    `gorm:"type:varchar(500);not null"`
	TestCount    int       `gorm:"not null"`
	Version      int       `gorm:"not null"`
	CreatedAt    time.Time `gorm:"autoCreateTime"`
	UpdatedAt    time.Time `gorm:"autoUpdateTime"`
}

func (TestCaseDAO) TableName() string {
	return "test_cases"
}

type testCaseRepository struct {
	db *gorm.DB
}

func NewTestCaseRepository(db *gorm.DB) outbound.TestCaseRepository {
	return &testCaseRepository{db: db}
}

func NewTestCaseObjectReferences(db *gorm.DB) outbound.TestCaseObjectReferences {
	return &testCaseRepository{db: db}
}

func NewOfficialTestCaseMetadataRepository(db *gorm.DB) outbound.OfficialTestCaseMetadataRepository {
	return &testCaseRepository{db: db}
}

func (r *testCaseRepository) Upsert(ctx context.Context, tc *entity.TestCase) error {
	dao := toTestCaseDAO(tc)

	err := problemDB(ctx, r.db).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "problem_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"zip_object_key",
			"test_count",
			"version",
			"updated_at",
		}),
	}).Create(dao).Error

	if err != nil {
		return err
	}

	updated, err := r.GetByProblemID(ctx, tc.ProblemID)
	if err != nil {
		return err
	}

	tc.ID = updated.ID
	tc.CreatedAt = updated.CreatedAt
	tc.UpdatedAt = updated.UpdatedAt

	return nil
}

func (r *testCaseRepository) GetByProblemID(ctx context.Context, problemID int64) (*entity.TestCase, error) {
	var dao TestCaseDAO

	if err := problemDB(ctx, r.db).
		Where("problem_id = ?", problemID).
		First(&dao).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrTestCaseNotFound
		}

		return nil, err
	}

	return toTestCaseEntity(&dao), nil
}

func (r *testCaseRepository) GetOfficialTestCaseMetadata(ctx context.Context, problemID int64) (outbound.OfficialTestCaseMetadata, error) {
	var metadata outbound.OfficialTestCaseMetadata
	// Read dataset metadata and limits from the same statement snapshot.
	columns := "tc.zip_object_key, tc.test_count, tc.version, p.time_limit, p.memory_limit"
	if schema.ProblemRuntimeVersion() == 15 {
		columns += ", p.judge_mode, p.forbid_includes"
	}
	err := r.db.WithContext(ctx).Table("test_cases AS tc").Select(columns).
		Joins("JOIN problems AS p ON p.id = tc.problem_id").
		Where("tc.problem_id = ?", problemID).
		Take(&metadata).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return outbound.OfficialTestCaseMetadata{}, domain.ErrTestCaseNotFound
	}
	return metadata, err
}

func (r *testCaseRepository) DeleteByProblemID(ctx context.Context, problemID int64) error {
	return problemDB(ctx, r.db).
		Where("problem_id = ?", problemID).
		Delete(&TestCaseDAO{}).Error
}

func (r *testCaseRepository) ListAllZipObjectKeys(ctx context.Context) ([]string, error) {
	// Any partially adopted review schema requires the complete retained reader.
	// Missing history then fails closed; it must never fall back to current-only
	// references and let the operator delete a frozen/uncertain dataset.
	ctx, cancel := context.WithTimeout(ctx, reviewUnitBudget)
	defer cancel()
	primary, err := r.db.DB()
	if err != nil {
		return nil, reviewUnitError(ctx, err)
	}
	var reviewSchema bool
	if err = primary.QueryRowContext(ctx, reviewArtifactSchemaSQL).Scan(&reviewSchema); err != nil {
		return nil, reviewUnitError(ctx, err)
	}
	query := `SELECT DISTINCT zip_object_key FROM public.test_cases`
	if reviewSchema {
		query = reviewArtifactReferences
	}
	return readTestcaseReferenceKeys(ctx, primary, query)
}

func toTestCaseDAO(tc *entity.TestCase) *TestCaseDAO {
	return &TestCaseDAO{
		ID:           tc.ID,
		ProblemID:    tc.ProblemID,
		ZipObjectKey: tc.ZipObjectKey,
		TestCount:    tc.TestCount,
		Version:      tc.Version,
		CreatedAt:    tc.CreatedAt,
		UpdatedAt:    tc.UpdatedAt,
	}
}

func toTestCaseEntity(dao *TestCaseDAO) *entity.TestCase {
	return &entity.TestCase{
		ID:           dao.ID,
		ProblemID:    dao.ProblemID,
		ZipObjectKey: dao.ZipObjectKey,
		TestCount:    dao.TestCount,
		Version:      dao.Version,
		CreatedAt:    dao.CreatedAt,
		UpdatedAt:    dao.UpdatedAt,
	}
}
