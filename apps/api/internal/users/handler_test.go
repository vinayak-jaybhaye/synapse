package users

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

type dmListService struct {
	Service
	dms []DMChannelResponse
}

func (s dmListService) GetDMs(context.Context, int64) ([]DMChannelResponse, error) {
	return s.dms, nil
}

func TestGetDMsReturnsJSONArray(t *testing.T) {
	for _, tc := range []struct {
		name string
		dms  []DMChannelResponse
	}{
		{name: "no conversations"},
		{name: "existing conversation", dms: []DMChannelResponse{
			{ChannelID: 42, Recipient: UserSummary{ID: 2, Username: "recipient"}},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := gin.New()
			router.GET("/users/@me/dms", func(c *gin.Context) {
				c.Set("user_id", int64(1))
				NewHandler(dmListService{dms: tc.dms}).GetDMs(c)
			})

			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/users/@me/dms", nil))
			if response.Code != http.StatusOK {
				t.Fatalf("expected status 200, got %d: %s", response.Code, response.Body.String())
			}

			var dms []DMChannelResponse
			if err := json.Unmarshal(response.Body.Bytes(), &dms); err != nil {
				t.Fatal(err)
			}
			if dms == nil || len(dms) != len(tc.dms) {
				t.Fatalf("expected a JSON array with %d conversations, got %s", len(tc.dms), response.Body.String())
			}
			if len(dms) > 0 && dms[0] != tc.dms[0] {
				t.Fatalf("returned conversation differs: %#v", dms[0])
			}
		})
	}
}
