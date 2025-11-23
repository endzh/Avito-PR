package store

import (
	"avito/internal/errors"
	"avito/internal/models"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	_ "github.com/lib/pq"
)

type PostgresStore struct {
	db           *sql.DB
	queryBuilder *QueryBuilderImpl
	txManager    TransactionManager
	lockManager  LockManager
	logger       Logger
}

func NewPostgresStore(connStr string, logger Logger) (*PostgresStore, error) {
	db, err := sql.Open("postgres", connStr)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("ping database: %w", err)
	}

	queryBuilder := NewQueryBuilder()
	txManager := NewTransactionManager(db, logger)
	lockManager := NewAdvisoryLock(db, logger)

	return &PostgresStore{
		db:           db,
		queryBuilder: queryBuilder,
		txManager:    txManager,
		lockManager:  lockManager,
		logger:       logger,
	}, nil
}

func (s *PostgresStore) DB() *sql.DB {
	return s.db
}

func (s *PostgresStore) getQueryExecutor(ctx context.Context) interface {
	QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row
	ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error)
} {
	if tx, ok := GetTx(ctx); ok {
		return tx
	}
	return s.db
}

func (s *PostgresStore) CreateTeam(ctx context.Context, team *models.Team) error {
	_, ok := GetTx(ctx)
	if !ok {
		return s.txManager.Do(ctx, func(ctx context.Context) error {
			return s.createTeamOperation(ctx, team)
		})
	}
	return s.createTeamOperation(ctx, team)
}

func (s *PostgresStore) createTeamOperation(ctx context.Context, team *models.Team) error {
	tx, ok := GetTx(ctx)
	if !ok {
		return fmt.Errorf("transaction not found in context")
	}

	var exists bool
	err := tx.QueryRowContext(ctx,
		"SELECT EXISTS(SELECT 1 FROM teams WHERE team_name = $1)",
		team.TeamName,
	).Scan(&exists)

	if err != nil {
		s.logger.Error(ctx, "failed to check team existence",
			"team_name", team.TeamName, "error", err)
		return errors.Wrap(err, "check team existence", "team_name", team.TeamName)
	}

	if exists {
		return errors.ErrTeamExists
	}

	_, err = tx.ExecContext(ctx,
		"INSERT INTO teams (team_name) VALUES ($1)",
		team.TeamName,
	)
	if err != nil {
		s.logger.Error(ctx, "failed to insert team",
			"team_name", team.TeamName, "error", err)
		return errors.Wrap(err, "insert team", "team_name", team.TeamName)
	}

	for _, member := range team.Members {
		_, err = tx.ExecContext(ctx, `
            INSERT INTO users (user_id, username, team_name, is_active) 
            VALUES ($1, $2, $3, $4)
            ON CONFLICT (user_id) DO UPDATE SET 
                username = EXCLUDED.username,
                team_name = EXCLUDED.team_name,
                is_active = EXCLUDED.is_active
        `, member.UserID, member.Username, team.TeamName, member.IsActive)
		if err != nil {
			s.logger.Error(ctx, "failed to insert user",
				"user_id", member.UserID, "team_name", team.TeamName, "error", err)
			return errors.Wrap(err, "insert user", "user_id", member.UserID, "team_name", team.TeamName)
		}
	}

	s.logger.Info(ctx, "team created successfully",
		"team_name", team.TeamName, "member_count", len(team.Members))
	return nil
}

func (s *PostgresStore) GetTeam(ctx context.Context, teamName string) (*models.Team, error) {
	var team models.Team
	team.TeamName = teamName

	executor := s.getQueryExecutor(ctx)
	rows, err := executor.QueryContext(ctx, `
        SELECT user_id, username, is_active 
        FROM users 
        WHERE team_name = $1
    `, teamName)

	if err != nil {
		s.logger.Error(ctx, "failed to query team members",
			"team_name", teamName, "error", err)
		return nil, errors.Wrap(err, "query team members", "team_name", teamName)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			s.logger.Warn(ctx, "failed to close rows", "error", closeErr)
		}
	}()

	for rows.Next() {
		var user models.User
		if err := rows.Scan(&user.UserID, &user.Username, &user.IsActive); err != nil {
			s.logger.Error(ctx, "failed to scan user", "error", err)
			return nil, errors.Wrap(err, "scan user", "team_name", teamName)
		}
		user.TeamName = teamName
		team.Members = append(team.Members, user)
	}

	if err := rows.Err(); err != nil {
		s.logger.Error(ctx, "rows iteration error", "error", err)
		return nil, errors.Wrap(err, "rows error", "team_name", teamName)
	}

	if len(team.Members) == 0 {
		s.logger.Warn(ctx, "team not found or has no members", "team_name", teamName)
		return nil, errors.ErrNotFound
	}

	return &team, nil
}

func (s *PostgresStore) UpdateUserActivity(ctx context.Context, userID string, isActive bool) (*models.User, error) {
	var user models.User

	executor := s.getQueryExecutor(ctx)
	err := executor.QueryRowContext(ctx, `
        UPDATE users SET is_active = $1 
        WHERE user_id = $2 
        RETURNING user_id, username, team_name, is_active
    `, isActive, userID).Scan(&user.UserID, &user.Username, &user.TeamName, &user.IsActive)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			s.logger.Warn(ctx, "user not found for activity update", "user_id", userID)
			return nil, errors.ErrNotFound
		}
		s.logger.Error(ctx, "failed to update user activity",
			"user_id", userID, "is_active", isActive, "error", err)
		return nil, errors.Wrap(err, "update user activity", "user_id", userID, "is_active", isActive)
	}

	action := "activated"
	if !isActive {
		action = "deactivated"
	}
	s.logger.Info(ctx, "user activity updated",
		"user_id", userID, "action", action)

	return &user, nil
}

func (s *PostgresStore) CreatePR(ctx context.Context, pr *models.PullRequest) error {
	reviewersJSON, err := json.Marshal(pr.AssignedReviewers)
	if err != nil {
		s.logger.Error(ctx, "failed to marshal reviewers",
			"pr_id", pr.PullRequestID, "error", err)
		return errors.Wrap(err, "marshal reviewers", "pr_id", pr.PullRequestID)
	}

	executor := s.getQueryExecutor(ctx)
	_, err = executor.ExecContext(ctx, `
        INSERT INTO pull_requests (pull_request_id, pull_request_name, author_id, status, assigned_reviewers, created_at)
        VALUES ($1, $2, $3, $4, $5, $6)
    `, pr.PullRequestID, pr.PullRequestName, pr.AuthorID, pr.Status, reviewersJSON, pr.CreatedAt)

	if err != nil {
		s.logger.Error(ctx, "failed to create PR",
			"pr_id", pr.PullRequestID, "author_id", pr.AuthorID, "error", err)

		if strings.Contains(err.Error(), "unique constraint") {
			return errors.ErrPRExists
		}
		return errors.Wrap(err, "create PR", "pr_id", pr.PullRequestID, "author_id", pr.AuthorID)
	}

	s.logger.Info(ctx, "PR created successfully",
		"pr_id", pr.PullRequestID,
		"author_id", pr.AuthorID,
		"reviewer_count", len(pr.AssignedReviewers))
	return nil
}

func (s *PostgresStore) GetPR(ctx context.Context, prID string) (*models.PullRequest, error) {
	var pr models.PullRequest
	var reviewersJSON string
	var mergedAt sql.NullTime

	err := s.db.QueryRowContext(ctx, `
        SELECT pull_request_id, pull_request_name, author_id, status, assigned_reviewers, created_at, merged_at
        FROM pull_requests 
        WHERE pull_request_id = $1
    `, prID).Scan(&pr.PullRequestID, &pr.PullRequestName, &pr.AuthorID, &pr.Status, &reviewersJSON, &pr.CreatedAt, &mergedAt)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			s.logger.Warn(ctx, "PR not found", "pr_id", prID)
			return nil, errors.ErrNotFound
		}
		s.logger.Error(ctx, "failed to get PR", "pr_id", prID, "error", err)
		return nil, errors.Wrap(err, "get PR", "pr_id", prID)
	}

	if mergedAt.Valid {
		pr.MergedAt = &mergedAt.Time
	}

	err = json.Unmarshal([]byte(reviewersJSON), &pr.AssignedReviewers)
	if err != nil {
		s.logger.Error(ctx, "failed to unmarshal reviewers", "pr_id", prID, "error", err)
		return nil, errors.Wrap(err, "unmarshal reviewers", "pr_id", prID)
	}

	return &pr, nil
}

func (s *PostgresStore) MergePR(ctx context.Context, prID string) (*models.PullRequest, error) {
	var pr models.PullRequest
	var reviewersJSON string
	var mergedAt sql.NullTime

	err := s.db.QueryRowContext(ctx, `
        UPDATE pull_requests 
        SET status = 'MERGED', merged_at = CASE WHEN merged_at IS NULL THEN NOW() ELSE merged_at END
        WHERE pull_request_id = $1
        RETURNING pull_request_id, pull_request_name, author_id, status, assigned_reviewers, created_at, merged_at
    `, prID).Scan(&pr.PullRequestID, &pr.PullRequestName, &pr.AuthorID, &pr.Status, &reviewersJSON, &pr.CreatedAt, &mergedAt)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			s.logger.Warn(ctx, "PR not found for merge", "pr_id", prID)
			return nil, errors.ErrNotFound
		}
		s.logger.Error(ctx, "failed to merge PR", "pr_id", prID, "error", err)
		return nil, errors.Wrap(err, "merge PR", "pr_id", prID)
	}

	if mergedAt.Valid {
		pr.MergedAt = &mergedAt.Time
	}

	err = json.Unmarshal([]byte(reviewersJSON), &pr.AssignedReviewers)
	if err != nil {
		s.logger.Error(ctx, "failed to unmarshal reviewers after merge", "pr_id", prID, "error", err)
		return nil, errors.Wrap(err, "unmarshal reviewers", "pr_id", prID)
	}

	s.logger.Info(ctx, "PR merged successfully", "pr_id", prID)
	return &pr, nil
}

func (s *PostgresStore) UpdatePRReviewers(ctx context.Context, prID string, reviewers []string) error {
	reviewersJSON, err := json.Marshal(reviewers)
	if err != nil {
		s.logger.Error(ctx, "failed to marshal reviewers for update",
			"pr_id", prID, "error", err)
		return errors.Wrap(err, "marshal reviewers", "pr_id", prID)
	}

	executor := s.getQueryExecutor(ctx)
	_, err = executor.ExecContext(ctx, `
        UPDATE pull_requests 
        SET assigned_reviewers = $1
        WHERE pull_request_id = $2 AND status = 'OPEN'
    `, reviewersJSON, prID)

	if err != nil {
		s.logger.Error(ctx, "failed to update PR reviewers",
			"pr_id", prID, "error", err)
		return errors.Wrap(err, "update PR reviewers", "pr_id", prID)
	}

	return nil
}

func (s *PostgresStore) GetActiveTeamMembers(ctx context.Context, teamName string, excludeUsers []string) ([]models.User, error) {
	query, args, err := s.queryBuilder.BuildUserQuery(UserFilters{
		TeamName:     teamName,
		IsActive:     &[]bool{true}[0],
		ExcludeUsers: excludeUsers,
	})
	if err != nil {
		s.logger.Error(ctx, "failed to build user query",
			"team_name", teamName, "error", err)
		return nil, errors.Wrap(err, "build query", "team_name", teamName)
	}

	executor := s.getQueryExecutor(ctx)
	rows, err := executor.QueryContext(ctx, query, args...)
	if err != nil {
		s.logger.Error(ctx, "failed to query active team members",
			"team_name", teamName, "error", err)
		return nil, errors.Wrap(err, "query active team members", "team_name", teamName)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			s.logger.Warn(ctx, "failed to close rows", "error", closeErr)
		}
	}()

	var users []models.User
	for rows.Next() {
		var user models.User
		if err := rows.Scan(&user.UserID, &user.Username, &user.TeamName, &user.IsActive); err != nil {
			s.logger.Error(ctx, "failed to scan user", "error", err)
			return nil, errors.Wrap(err, "scan user", "team_name", teamName)
		}
		users = append(users, user)
	}

	if err := rows.Err(); err != nil {
		s.logger.Error(ctx, "rows iteration error", "error", err)
		return nil, errors.Wrap(err, "rows error", "team_name", teamName)
	}

	s.logger.Debug(ctx, "retrieved active team members",
		"team_name", teamName, "count", len(users))
	return users, nil
}

func (s *PostgresStore) GetUserTeam(ctx context.Context, userID string) (string, error) {
	var teamName string
	executor := s.getQueryExecutor(ctx)
	err := executor.QueryRowContext(ctx, "SELECT team_name FROM users WHERE user_id = $1", userID).Scan(&teamName)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			s.logger.Warn(ctx, "user not found", "user_id", userID)
			return "", errors.ErrNotFound
		}
		s.logger.Error(ctx, "failed to get user team", "user_id", userID, "error", err)
		return "", errors.Wrap(err, "get user team", "user_id", userID)
	}

	return teamName, nil
}

func (s *PostgresStore) GetUserReviewPRs(ctx context.Context, userID string) ([]models.PullRequestShort, error) {
	query, args, err := s.queryBuilder.BuildPRQuery(PRFilters{
		HasReviewer: userID,
	})
	if err != nil {
		s.logger.Error(ctx, "failed to build PR query",
			"user_id", userID, "error", err)
		return nil, errors.Wrap(err, "build query", "user_id", userID)
	}

	executor := s.getQueryExecutor(ctx)
	rows, err := executor.QueryContext(ctx, query, args...)
	if err != nil {
		s.logger.Error(ctx, "failed to query user review PRs",
			"user_id", userID, "error", err)
		return nil, errors.Wrap(err, "query user review PRs", "user_id", userID)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			s.logger.Warn(ctx, "failed to close rows", "error", closeErr)
		}
	}()

	var prs []models.PullRequestShort
	for rows.Next() {
		var pr models.PullRequestShort
		var reviewersJSON string
		var createdAt time.Time
		var mergedAt sql.NullTime

		if err := rows.Scan(&pr.PullRequestID, &pr.PullRequestName, &pr.AuthorID, &pr.Status,
			&reviewersJSON, &createdAt, &mergedAt); err != nil {
			s.logger.Error(ctx, "failed to scan PR", "error", err)
			return nil, errors.Wrap(err, "scan PR", "user_id", userID)
		}
		prs = append(prs, pr)
	}

	if err := rows.Err(); err != nil {
		s.logger.Error(ctx, "rows iteration error", "error", err)
		return nil, errors.Wrap(err, "rows error", "user_id", userID)
	}

	return prs, nil
}

type TransactionManagerImpl struct {
	db     *sql.DB
	logger Logger
}

func NewTransactionManager(db *sql.DB, logger Logger) *TransactionManagerImpl {
	return &TransactionManagerImpl{
		db:     db,
		logger: logger,
	}
}

func (tm *TransactionManagerImpl) Do(ctx context.Context, fn func(ctx context.Context) error) error {
	tx, err := tm.db.BeginTx(ctx, nil)
	if err != nil {
		tm.logger.Error(ctx, "failed to begin transaction", "error", err)
		return fmt.Errorf("begin transaction: %w", err)
	}

	ctxWithTx := WithTx(ctx, tx)

	if err := fn(ctxWithTx); err != nil {
		if rollbackErr := tx.Rollback(); rollbackErr != nil {
			tm.logger.Error(ctx, "failed to rollback transaction", "error", rollbackErr)
			return fmt.Errorf("rollback transaction: %w (original error: %v)", rollbackErr, err)
		}
		return err
	}

	if err := tx.Commit(); err != nil {
		tm.logger.Error(ctx, "failed to commit transaction", "error", err)
		return fmt.Errorf("commit transaction: %w", err)
	}

	return nil
}

type AdvisoryLock struct {
	db     *sql.DB
	logger Logger
}

func NewAdvisoryLock(db *sql.DB, logger Logger) *AdvisoryLock {
	return &AdvisoryLock{
		db:     db,
		logger: logger,
	}
}

func (al *AdvisoryLock) LockPR(ctx context.Context, prID string) (func() error, error) {
	lockID := hashString(prID)

	var acquired bool
	err := al.db.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", lockID).Scan(&acquired)
	if err != nil {
		al.logger.Error(ctx, "failed to acquire advisory lock", "pr_id", prID, "error", err)
		return nil, fmt.Errorf("acquire lock: %w", err)
	}

	if !acquired {
		al.logger.Warn(ctx, "advisory lock not acquired", "pr_id", prID)
		return nil, fmt.Errorf("lock not acquired for PR: %s", prID)
	}

	al.logger.Debug(ctx, "advisory lock acquired", "pr_id", prID, "lock_id", lockID)

	unlock := func() error {
		_, err := al.db.ExecContext(context.Background(), "SELECT pg_advisory_unlock($1)", lockID)
		if err != nil {
			al.logger.Error(ctx, "failed to release advisory lock", "pr_id", prID, "error", err)
			return fmt.Errorf("release lock: %w", err)
		}
		al.logger.Debug(ctx, "advisory lock released", "pr_id", prID, "lock_id", lockID)
		return nil
	}

	return unlock, nil
}

func hashString(s string) int64 {
	var hash int64
	for _, c := range s {
		hash = hash*31 + int64(c)
	}
	if hash < 0 {
		hash = -hash
	}
	return hash
}

type QueryBuilderImpl struct{}

func NewQueryBuilder() *QueryBuilderImpl {
	return &QueryBuilderImpl{}
}

func (qb *QueryBuilderImpl) BuildUserQuery(filters UserFilters) (string, []interface{}, error) {
	var conditions []string
	var args []interface{}
	argIndex := 1

	if filters.TeamName != "" {
		conditions = append(conditions, fmt.Sprintf("team_name = $%d", argIndex))
		args = append(args, filters.TeamName)
		argIndex++
	}

	if filters.IsActive != nil {
		conditions = append(conditions, fmt.Sprintf("is_active = $%d", argIndex))
		args = append(args, *filters.IsActive)
		argIndex++
	}

	if len(filters.ExcludeUsers) > 0 {
		placeholders := make([]string, len(filters.ExcludeUsers))
		for i, userID := range filters.ExcludeUsers {
			placeholders[i] = fmt.Sprintf("$%d", argIndex)
			args = append(args, userID)
			argIndex++
		}
		conditions = append(conditions, fmt.Sprintf("user_id NOT IN (%s)", strings.Join(placeholders, ", ")))
	}

	query := "SELECT user_id, username, team_name, is_active FROM users"
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}

	return query, args, nil
}

func (qb *QueryBuilderImpl) BuildPRQuery(filters PRFilters) (string, []interface{}, error) {
	var conditions []string
	var args []interface{}
	argIndex := 1

	if filters.Status != "" {
		conditions = append(conditions, fmt.Sprintf("status = $%d", argIndex))
		args = append(args, filters.Status)
		argIndex++
	}

	if filters.HasReviewer != "" {
		conditions = append(conditions, fmt.Sprintf("assigned_reviewers::jsonb ? $%d", argIndex))
		args = append(args, filters.HasReviewer)
		argIndex++
	}

	query := `SELECT pull_request_id, pull_request_name, author_id, status, 
	          assigned_reviewers, created_at, merged_at 
	          FROM pull_requests`
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}

	return query, args, nil
}

type AuthorizationServiceStub struct{}

func NewAuthorizationService() *AuthorizationServiceStub {
	return &AuthorizationServiceStub{}
}
