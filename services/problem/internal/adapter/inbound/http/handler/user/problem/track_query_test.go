package problem

import (
	"context"
	"github.com/gin-gonic/gin"
	"go-judge-system/services/problem/internal/application/dto"
	"net/http/httptest"
	"testing"
)

type trackQueryUseCase struct{ calls int }

func (u *trackQueryUseCase) Execute(_ context.Context, _ dto.ListProblemsRequest) (dto.ListProblemsResponse, error) {
	u.calls++
	return dto.ListProblemsResponse{Items: []dto.ProblemResponse{}}, nil
}
func TestTrackQueryExactAndSingle(t *testing.T) {
	for _, q := range []struct {
		query  string
		status int
	}{{"", 200}, {"?track=dsa", 200}, {"?track=beyond-leetcode", 200}, {"?track=", 400}, {"?track=null", 400}, {"?track=DSA", 400}, {"?track=%20dsa%20", 400}, {"?track=system-design", 400}, {"?track=dsa&track=dsa", 400}, {"?track=dsa,beyond-leetcode", 400}} {
		uc := &trackQueryUseCase{}
		router := gin.New()
		router.GET("/problems", NewListProblemsHandler(uc).Handle)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest("GET", "/problems"+q.query, nil))
		if recorder.Code != q.status {
			t.Fatalf("%s got %d: %s", q.query, recorder.Code, recorder.Body.String())
		}
		if q.status == 400 && uc.calls != 0 {
			t.Fatal("invalid track reached application")
		}
	}
}
