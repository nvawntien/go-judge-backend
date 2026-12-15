package postgres

import (
	"context"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"gorm.io/gorm"
)

type solvedTags struct{ db *gorm.DB }

func NewSolvedTags(db *gorm.DB) outbound.SolvedTags { return solvedTags{db} }
func (r solvedTags) CountVisible(ctx context.Context, ids []int64, tracks []contenttrack.Track) ([]outbound.SolvedTag, error) {
	var rows []outbound.SolvedTag
	err := r.db.WithContext(ctx).Raw(`SELECT t.slug,t.name,count(DISTINCT p.id) AS solved
 FROM problems p JOIN problem_tags pt ON p.id=pt.problem_id JOIN tags t ON t.id=pt.tag_id
 WHERE p.id IN ? AND p.track IN ? AND NOT p.is_hidden AND p.deleted_at IS NULL
 AND t.is_active AND t.deleted_at IS NULL
 GROUP BY t.slug,t.name ORDER BY solved DESC,t.slug COLLATE "C"`, ids, tracks).Scan(&rows).Error
	return rows, err
}
