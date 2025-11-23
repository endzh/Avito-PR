package store

import (
	"avito/internal/logger"
	"avito/internal/models"
	"context"
	"database/sql"
)

type Logger = logger.Logger

type TeamRepository interface {
	CreateTeam(ctx context.Context, team *models.Team) error
	GetTeam(ctx context.Context, teamName string) (*models.Team, error)
}

type UserRepository interface {
	UpdateUserActivity(ctx context.Context, userID string, isActive bool) (*models.User, error)
	GetActiveTeamMembers(ctx context.Context, teamName string, excludeUsers []string) ([]models.User, error)
	GetUserTeam(ctx context.Context, userID string) (string, error)
}

type PRRepository interface {
	CreatePR(ctx context.Context, pr *models.PullRequest) error
	GetPR(ctx context.Context, prID string) (*models.PullRequest, error)
	MergePR(ctx context.Context, prID string) (*models.PullRequest, error)
	UpdatePRReviewers(ctx context.Context, prID string, reviewers []string) error
	GetUserReviewPRs(ctx context.Context, userID string) ([]models.PullRequestShort, error)
}

type TransactionManager interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}

type LockManager interface {
	LockPR(ctx context.Context, prID string) (func() error, error)
}

type QueryBuilder interface {
	BuildUserQuery(filters UserFilters) (string, []interface{}, error)
	BuildPRQuery(filters PRFilters) (string, []interface{}, error)
}

type AuthorizationService interface{}

type UserFilters struct {
	TeamName     string
	IsActive     *bool
	ExcludeUsers []string
}

type PRFilters struct {
	Status      string
	HasReviewer string
}

type txKey struct{}

func GetTx(ctx context.Context) (*sql.Tx, bool) {
	tx, ok := ctx.Value(txKey{}).(*sql.Tx)
	return tx, ok
}

func WithTx(ctx context.Context, tx *sql.Tx) context.Context {
	return context.WithValue(ctx, txKey{}, tx)
}
