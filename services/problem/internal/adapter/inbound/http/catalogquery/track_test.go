package catalogquery_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/middleware"
	"go-judge-system/pkg/rbac"
	admin "go-judge-system/services/problem/internal/adapter/inbound/http/handler/admin/problem"
	user "go-judge-system/services/problem/internal/adapter/inbound/http/handler/user/problem"
	"go-judge-system/services/problem/internal/application/dto"
)

type publicList struct {
	calls   int
	request dto.ListProblemsRequest
}

func (u *publicList) Execute(_ context.Context, req dto.ListProblemsRequest) (dto.ListProblemsResponse, error) {
	u.calls++
	u.request = req
	return dto.ListProblemsResponse{}, nil
}

type privateList struct{ publicList }

func (u *privateList) Execute(_ context.Context, _ auth.Claims, req dto.ListProblemsRequest) (dto.ListProblemsResponse, error) {
	return u.publicList.Execute(context.Background(), req)
}
func TestCatalogRawQueryAcrossRoutes(t *testing.T) {
	for _, route := range []string{"public", "personal", "own", "staff"} {
		for _, tc := range []struct {
			raw, track string
			status     int
		}{
			{"", "", 200}, {"track=dsa", "dsa", 200}, {"track=%64%73%61", "dsa", 200},
			{"track=beyond%2Dleetcode", "beyond-leetcode", 200},
			{"track=dsa&page=2&limit=5&difficulty=easy&search=hello%3Bworld&tag_slug=arrays", "dsa", 200},
			{"track=%ZZ", "", 400}, {"track=dsa&track=%ZZ", "", 400},
			{"track=%ZZ&track=dsa", "", 400}, {"track=beyond-leetcode;ignored=x", "", 400},
			{"%ZZ=dsa", "", 400}, {"track=dsa&search=%ZZ", "", 400},
			{"track=", "", 400}, {"track=dsa&track=dsa", "", 400}, {"track=dsa&track=", "", 400},
			{"track=system-design", "", 400}, {"track=DSA", "", 400}, {"track=%20dsa", "", 400},
		} {
			t.Run(route+"/"+tc.raw, func(t *testing.T) {
				uc := &publicList{}
				private := &privateList{}
				router := gin.New()
				if route != "public" {
					router.Use(func(c *gin.Context) {
						role := rbac.RoleUser
						if route == "staff" {
							role = rbac.RoleAdmin
						}
						auth.SetClaims(c, auth.Claims{UserID: "synthetic", Role: role})
					})
				}
				switch route {
				case "public":
					router.GET("/catalog", user.NewListProblemsHandler(uc).Handle)
				case "personal":
					router.GET("/catalog", user.NewListProblemsHandler(uc).HandlePersonal)
				case "own":
					router.GET("/catalog", user.NewListMyProblemsHandler(private).Handle)
					uc = &private.publicList
				case "staff":
					router.GET("/catalog", admin.NewListProblemsHandler(private).Handle)
					uc = &private.publicList
				}
				rec := httptest.NewRecorder()
				req := httptest.NewRequest("GET", "/catalog", nil)
				req.URL.RawQuery = tc.raw
				router.ServeHTTP(rec, req)
				if rec.Code != tc.status {
					t.Fatalf("status %d want %d: %s", rec.Code, tc.status, rec.Body.String())
				}
				if route == "personal" && (rec.Header().Get("Cache-Control") != "no-store" || (tc.status == 200 && uc.request.Actor.UserID != "synthetic")) {
					t.Fatal("personal response did not bind actor or cache policy")
				}
				if tc.status == 400 {
					var body struct {
						Code int `json:"code"`
					}
					if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
						t.Fatal(err)
					}
					if body.Code != 40000 || uc.calls != 0 {
						t.Fatalf("code=%d calls=%d", body.Code, uc.calls)
					}
				} else {
					if uc.calls != 1 {
						t.Fatalf("calls=%d", uc.calls)
					}
					if tc.track == "" {
						if uc.request.Track != nil {
							t.Fatal("omission lost")
						}
					} else if uc.request.Track == nil || string(*uc.request.Track) != tc.track {
						t.Fatalf("track=%v", uc.request.Track)
					}
					if uc.request.Search != "" && (uc.request.Page != 2 || uc.request.Limit != 5 || uc.request.Search != "hello;world" || uc.request.TagSlug != "arrays" || uc.request.Difficulty != "easy") {
						t.Fatalf("filters changed: %+v", uc.request)
					}
				}
			})
		}
	}
}

// The existing gateway-trusting auth middleware still runs before catalog syntax.
func TestPrivateCatalogAuthenticationPrecedesQueryValidation(t *testing.T) {
	for _, route := range []string{"own", "staff"} {
		for _, raw := range []string{"track=dsa", "track=%ZZ"} {
			t.Run(route+raw, func(t *testing.T) {
				uc := &privateList{}
				router := gin.New()
				router.Use(middleware.NewAuthMiddleware(nil))
				if route == "own" {
					router.GET("/catalog", user.NewListMyProblemsHandler(uc).Handle)
				} else {
					router.GET("/catalog", admin.NewListProblemsHandler(uc).Handle)
				}
				rec := httptest.NewRecorder()
				req := httptest.NewRequest("GET", "/catalog", nil)
				req.URL.RawQuery = raw
				router.ServeHTTP(rec, req)
				if rec.Code != 401 || uc.calls != 0 {
					t.Fatalf("status=%d calls=%d", rec.Code, uc.calls)
				}
			})
		}
	}
}
