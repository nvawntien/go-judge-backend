package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"go-judge-system/services/contest/internal/application"
)

const maxBodyBytes = 32 << 10

// DecodeRequest reads one bounded JSON value into dst and rejects unknown fields.
func DecodeRequest(c *gin.Context, dst any) error {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return application.ErrInvalid
	}
	return nil
}

type PageQuery struct {
	Page int
	Size int
}

func ParsePage(c *gin.Context) (PageQuery, error) {
	page, pageErr := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, sizeErr := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if pageErr != nil || sizeErr != nil {
		return PageQuery{}, application.ErrInvalid
	}
	return PageQuery{Page: page, Size: size}, nil
}
