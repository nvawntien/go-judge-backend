package catalog

import (
	"context"

	pb "go-judge-system/pkg/pb/learning/v1"
	"go-judge-system/services/learning/internal/domain"
)

type Client struct{ Owner pb.PracticeCatalogClient }

func (c Client) Available(ctx context.Context, item domain.Item) (bool, error) {
	result, err := c.Owner.Check(ctx, &pb.Reference{Kind: string(item.Kind), Id: item.ID})
	if err != nil {
		return false, err
	}
	return result.GetAvailable(), nil
}
