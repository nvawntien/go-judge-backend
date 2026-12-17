package container

import (
	"database/sql"
	"encoding/json"
	"github.com/gin-gonic/gin"
	_ "github.com/jackc/pgx/v5/stdlib"
	"gorm.io/gorm"
	"net/http/httptest"
	"testing"
)

func TestProvideQuizHandlerUsesOwningPoolAndFailsClosed(t *testing.T) {
	if h, err := ProvideQuizHandler(nil); err == nil || h != nil {
		t.Fatal("missing database accepted")
	}
	// Lazy pool construction cannot connect, install schema or publish events.
	primary, err := sql.Open("pgx", "host=127.0.0.1 port=1 user=unused dbname=unused sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	if err = primary.Close(); err != nil {
		t.Fatal(err)
	}
	h, err := ProvideQuizHandler(&gorm.DB{Config: &gorm.Config{ConnPool: primary}})
	if err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/quizzes/:quiz_id", h.Detail)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/quizzes/a1000000-0000-4000-8000-000000000001", nil))
	var body map[string]any
	if err = json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if w.Code != 503 || w.Header().Get("Cache-Control") != "no-store" || body["msg"] != "quiz unavailable" || body["data"] != nil {
		t.Fatal(w.Code, w.Body)
	}
}
