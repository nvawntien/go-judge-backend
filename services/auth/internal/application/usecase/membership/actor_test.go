package membership

import (
	"context"
	"github.com/google/uuid"
	"go-judge-system/pkg/response"
	"go-judge-system/services/auth/internal/application/dto"
	"testing"
)

func TestMembershipMutationExpectedActorIsOnlyAnAssertion(t *testing.T) {
	for _, action := range []string{"checkout", "grant", "revoke"} {
		for _, mode := range []string{"match", "other-account", "invalid"} {
			t.Run(action+"/"+mode, func(t *testing.T) {
				s, repo, _, member, admin := membershipFixture()
				actor := admin
				if action == "checkout" {
					actor = member
				}
				expected := actor.UserID
				if mode == "other-account" {
					expected = uuid.NewString()
				}
				if mode == "invalid" {
					expected = "not-a-uuid"
				}
				var err error
				req := dto.MembershipRequest{RequestID: uuid.NewString(), ExpectedActorID: expected}
				switch action {
				case "checkout":
					_, err = s.Checkout(context.Background(), actor, dto.CheckoutRequest{RequestID: req.RequestID, Confirm: true, ExpectedActorID: expected})
				case "grant":
					_, err = s.Grant(context.Background(), actor, member.UserID, req)
				case "revoke":
					_, err = s.Revoke(context.Background(), actor, member.UserID, req)
				}
				if mode == "match" {
					if err != nil {
						t.Fatal(err)
					}
					return
				}
				code := response.CodeConflict
				if mode == "invalid" {
					code = response.CodeBadRequest
				}
				requireMembershipError(t, err, code)
				if repo.locks != 0 || repo.writes != 0 || len(repo.audits) != 0 {
					t.Fatal("retired/mismatched actor reached mutation")
				}
			})
		}
	}
}
