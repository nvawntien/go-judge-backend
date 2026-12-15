package container

import (
	"errors"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/database"
	shared "go-judge-system/pkg/grpc"
	pb "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/pkg/schema"
	in "go-judge-system/services/auth/internal/adapter/inbound/grpc"
	"go-judge-system/services/auth/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/auth/internal/application/usecase/user"
	"google.golang.org/grpc"
	"os"
)

func ServeRatingAccounts(cfg config.DatabaseConfig, directory *in.RankingDirectory) (func(), error) {
	addr := os.Getenv("AUTH_RATING_LISTEN")
	learning := os.Getenv("AUTH_RANKING_LEARNING_URI")
	discussion := os.Getenv("AUTH_DISCUSSION_URI")
	notification := os.Getenv("AUTH_PUBLICATION_NOTIFICATION_URI")
	if notification != "" && (addr == "" || directory == nil || directory.Followers == nil || notification == learning || notification == discussion || notification == os.Getenv("AUTH_RATING_CONTEST_URI") || schema.AuthRuntimeVersion() < 5) {
		return nil, errors.New("invalid publication identity")
	}
	if discussion != "" && (addr == "" || directory == nil || discussion == learning || discussion == os.Getenv("AUTH_RATING_CONTEST_URI")) {
		return nil, errors.New("invalid discussion identity")
	}
	if learning != "" && (addr == "" || directory == nil || learning == os.Getenv("AUTH_RATING_CONTEST_URI")) {
		return nil, errors.New("invalid ranking directory identities")
	}
	if addr == "" {
		return func() {}, nil
	}
	cfg.User = "auth_rating_reader"
	cfg.Password = os.Getenv("AUTH_RATING_PASSWORD")
	caller := os.Getenv("AUTH_RATING_CONTEST_URI")
	if cfg.Password == "" || caller == "" {
		return nil, errors.New("rating account configuration incomplete")
	}
	db, err := database.ConnectServiceDatabase(cfg, "auth", schema.AuthRuntimeVersion())
	if err != nil {
		return nil, err
	}
	pool, err := db.DB()
	if err != nil {
		return nil, err
	}
	current, err := postgres.NewCurrentAccountStateReader(db)
	if err != nil {
		pool.Close()
		return nil, err
	}
	snapshots, err := postgres.NewRatingAccountSnapshotStore(db)
	if err != nil {
		pool.Close()
		return nil, err
	}
	acl := map[string]string{pb.RatingAccounts_Visible_FullMethodName: caller, pb.RatingAccounts_Snapshot_FullMethodName: caller}
	if notification != "" {
		acl[pb.FollowerDirectory_Audience_FullMethodName] = notification
		if schema.AuthRuntimeVersion() == 6 {
			if directory.Premium == nil {
				pool.Close()
				return nil, errors.New("premium authority unavailable")
			}
			acl[pb.PremiumAuthority_Check_FullMethodName] = notification
		}
	}
	if learning != "" {
		acl[pb.RankingDirectory_ContestHandles_FullMethodName] = caller
		acl[pb.RankingDirectory_LearningHandles_FullMethodName] = learning
	}
	if discussion != "" {
		acl[pb.RankingDirectory_DiscussionHandles_FullMethodName] = discussion
	}
	stop, err := shared.ServeWorkload(addr, os.Getenv("AUTH_STATEMENT_TLS_DIR"), acl, func(reg grpc.ServiceRegistrar) {
		if notification != "" {
			pb.RegisterFollowerDirectoryServer(reg, directory.Followers)
			if schema.AuthRuntimeVersion() == 6 {
				pb.RegisterPremiumAuthorityServer(reg, directory.Premium)
			}
		}
		if learning != "" || discussion != "" {
			pb.RegisterRankingDirectoryServer(reg, directory)
		}
		pb.RegisterRatingAccountsServer(reg, &in.RatingAccounts{Visibility: user.NewAccountVisibility(current), History: user.NewRatingAccountSnapshots(snapshots)})
	})
	if err != nil {
		pool.Close()
		return nil, err
	}
	return func() { stop(); pool.Close() }, nil
}
