package postgres

import (
	"context"
	"gorm.io/gorm"
)

type PublicDirectory struct{ DB *gorm.DB }

func (d PublicDirectory) PublicHandles(ctx context.Context, ids []string) (map[string]string, error) {
	var users []UserDAO
	if err := d.DB.WithContext(ctx).Model(&UserDAO{}).Select("id", "username").Where("is_active AND NOT is_suspended AND id IN ?", ids).Find(&users).Error; err != nil {
		return nil, err
	}
	out := make(map[string]string, len(users))
	for _, u := range users {
		out[u.ID] = u.Username
	}
	return out, nil
}
