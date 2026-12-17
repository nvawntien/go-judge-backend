package contenttrack

import (
	"testing"
	"time"

	"go-judge-system/pkg/rbac"
)

func TestTrackAccessMatrix(t *testing.T) {
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	roles := []struct {
		name string
		role rbac.Role
	}{
		{"guest", ""}, {"user", rbac.RoleUser},
		{"moderator", rbac.RoleModerator}, {"admin", rbac.RoleAdmin},
		{"retired-role", "contributor"}, {"unknown-role", "owner"},
	}
	expiries := []struct {
		name  string
		until time.Time
	}{
		{"missing", time.Time{}},
		{"expired", now.Add(-time.Nanosecond)},
		{"exact", now},
		{"active", now.Add(time.Nanosecond)},
	}
	for _, role := range roles {
		for _, expiry := range expiries {
			for _, track := range []Track{DSA, BeyondLeetcode} {
				t.Run(role.name+"/"+expiry.name+"/"+string(track), func(t *testing.T) {
					want := Denied
					switch role.role {
					case "":
						want = Teaser
						if track == DSA {
							want = Full
						}
					case rbac.RoleUser:
						want = Teaser
						if track == DSA || expiry.name == "active" {
							want = Full
						}
					case rbac.RoleModerator, rbac.RoleAdmin:
						want = Full
					}
					if got := TrackAccess(track, role.role, expiry.until, now); got != want {
						t.Fatalf("got %v, want %v", got, want)
					}
				})
			}
		}
	}
}

func TestTrackAccessUnsupportedTracks(t *testing.T) {
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	for _, track := range []Track{"", "DSA", " dsa ", "system-design", "unknown", "dsa,beyond-leetcode"} {
		for _, role := range []rbac.Role{"", rbac.RoleUser, rbac.RoleModerator, rbac.RoleAdmin} {
			t.Run(string(track)+"/"+string(role), func(t *testing.T) {
				if got := TrackAccess(track, role, now.Add(time.Hour), now); got != Denied {
					t.Fatalf("unsupported track granted %v", got)
				}
			})
		}
	}
}

func TestTrackAccessExpiryUsesInstantAndRequestClock(t *testing.T) {
	expiry := time.Date(2026, 12, 11, 7, 0, 0, 0, time.FixedZone("UTC+7", 7*60*60))
	for _, tc := range []struct {
		name string
		now  time.Time
		want Access
	}{
		{"before", expiry.UTC().Add(-time.Nanosecond), Full},
		{"equal-in-different-zone", expiry.UTC(), Teaser},
		{"after", expiry.UTC().Add(time.Nanosecond), Teaser},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := TrackAccess(BeyondLeetcode, rbac.RoleUser, expiry, tc.now); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestTrackAccessZeroValueCannotAuthorize(t *testing.T) {
	var access Access
	if access != Denied || access == Full || access == Teaser {
		t.Fatal("zero value must deny access")
	}
}
