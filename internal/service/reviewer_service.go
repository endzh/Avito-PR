package service

import (
	"avito/internal/errors"
	"avito/internal/models"
	"context"
	"math/rand"
	"time"
)

type ReviewerService struct {
	teamRepo     TeamRepository
	userRepo     UserRepository
	prRepo       PRRepository
	txManager    TransactionManager
	lockManager  LockManager
	authService  AuthorizationService
	queryBuilder QueryBuilder
	logger       Logger
}

func NewReviewerService(
	teamRepo TeamRepository,
	userRepo UserRepository,
	prRepo PRRepository,
	txManager TransactionManager,
	lockManager LockManager,
	authService AuthorizationService,
	queryBuilder QueryBuilder,
	logger Logger,
) *ReviewerService {
	return &ReviewerService{
		teamRepo:     teamRepo,
		userRepo:     userRepo,
		prRepo:       prRepo,
		txManager:    txManager,
		lockManager:  lockManager,
		authService:  authService,
		queryBuilder: queryBuilder,
		logger:       logger,
	}
}

func (s *ReviewerService) CreateTeam(ctx context.Context, team *models.Team) (*models.Team, error) {
	if team == nil {
		s.logger.Error(ctx, "attempt to create nil team")
		return nil, errors.ErrInvalidInput
	}

	s.logger.Info(ctx, "creating team",
		"team_name", team.TeamName, "member_count", len(team.Members))

	startTime := time.Now()

	if err := s.validateTeam(team); err != nil {
		s.logger.Warn(ctx, "team validation failed",
			"team_name", team.TeamName, "error", err)
		return nil, err
	}

	var createdTeam *models.Team
	err := s.txManager.Do(ctx, func(ctx context.Context) error {
		if err := s.teamRepo.CreateTeam(ctx, team); err != nil {
			return errors.Wrap(err, "create team", "team_name", team.TeamName)
		}

		var err error
		createdTeam, err = s.teamRepo.GetTeam(ctx, team.TeamName)
		return err
	})

	if err != nil {
		s.logger.Error(ctx, "failed to create team in transaction",
			"team_name", team.TeamName, "error", err,
			"duration_ms", time.Since(startTime).Milliseconds())
		return nil, err
	}

	s.logger.Info(ctx, "team created successfully",
		"team_name", team.TeamName,
		"member_count", len(team.Members),
		"duration_ms", time.Since(startTime).Milliseconds())

	return createdTeam, nil
}

func (s *ReviewerService) CreatePR(ctx context.Context, prID, prName, authorID string) (*models.PullRequest, error) {
	if prID == "" || prName == "" || authorID == "" {
		s.logger.Warn(ctx, "invalid input for PR creation",
			"pr_id", prID, "pr_name", prName, "author_id", authorID)
		return nil, errors.ErrInvalidInput
	}

	s.logger.Info(ctx, "creating PR",
		"pr_id", prID, "pr_name", prName, "author_id", authorID)

	startTime := time.Now()

	authorTeam, err := s.userRepo.GetUserTeam(ctx, authorID)
	if err != nil {
		if errors.Is(err, errors.ErrNotFound) {
			s.logger.Warn(ctx, "author not found",
				"author_id", authorID, "error", err)
			return nil, errors.ErrNotFound
		}
		s.logger.Error(ctx, "failed to get author team",
			"author_id", authorID, "error", err)
		return nil, errors.Wrap(err, "get author team", "author_id", authorID)
	}

	availableReviewers, err := s.userRepo.GetActiveTeamMembers(ctx, authorTeam, []string{authorID})
	if err != nil {
		s.logger.Error(ctx, "failed to get active team members",
			"team_name", authorTeam, "error", err)
		return nil, errors.Wrap(err, "get active team members", "team_name", authorTeam)
	}

	assignedReviewers := s.selectReviewers(availableReviewers, 2)

	pr := &models.PullRequest{
		PullRequestID:     prID,
		PullRequestName:   prName,
		AuthorID:          authorID,
		Status:            "OPEN",
		AssignedReviewers: assignedReviewers,
		CreatedAt:         time.Now(),
	}

	if err := s.prRepo.CreatePR(ctx, pr); err != nil {
		if errors.Is(err, errors.ErrPRExists) {
			s.logger.Warn(ctx, "PR already exists", "pr_id", prID)
			return nil, errors.ErrPRExists
		}
		s.logger.Error(ctx, "failed to create PR in database",
			"pr_id", prID, "error", err)
		return nil, errors.Wrap(err, "create PR in database", "pr_id", prID)
	}

	s.logger.Info(ctx, "PR created successfully",
		"pr_id", prID,
		"author_id", authorID,
		"reviewer_count", len(assignedReviewers),
		"duration_ms", time.Since(startTime).Milliseconds())

	return pr, nil
}

func (s *ReviewerService) GetTeam(ctx context.Context, teamName string) (*models.Team, error) {
	if teamName == "" {
		return nil, errors.ErrInvalidInput
	}
	return s.teamRepo.GetTeam(ctx, teamName)
}

func (s *ReviewerService) UpdateUserActivity(ctx context.Context, userID string, isActive bool) (*models.User, error) {
	if userID == "" {
		return nil, errors.ErrInvalidInput
	}
	return s.userRepo.UpdateUserActivity(ctx, userID, isActive)
}

func (s *ReviewerService) MergePR(ctx context.Context, prID string) (*models.PullRequest, error) {
	if prID == "" {
		s.logger.Warn(ctx, "empty PR ID for merge")
		return nil, errors.ErrInvalidInput
	}

	pr, err := s.prRepo.MergePR(ctx, prID)
	if err != nil {
		if errors.Is(err, errors.ErrNotFound) {
			s.logger.Warn(ctx, "PR not found for merge", "pr_id", prID)
			return nil, errors.ErrNotFound
		}
		s.logger.Error(ctx, "failed to merge PR", "pr_id", prID, "error", err)
		return nil, errors.Wrap(err, "merge PR", "pr_id", prID)
	}

	s.logger.Info(ctx, "PR merged successfully", "pr_id", prID)
	return pr, nil
}

func (s *ReviewerService) ReassignReviewer(ctx context.Context, prID, oldUserID string) (*models.PullRequest, string, error) {
	if prID == "" || oldUserID == "" {
		s.logger.Warn(ctx, "invalid input for reassignment",
			"pr_id", prID, "old_user_id", oldUserID)
		return nil, "", errors.ErrInvalidInput
	}

	s.logger.Info(ctx, "reassigning reviewer",
		"pr_id", prID, "old_user_id", oldUserID)

	startTime := time.Now()

	unlock, err := s.lockManager.LockPR(ctx, prID)
	if err != nil {
		s.logger.Error(ctx, "failed to acquire PR lock",
			"pr_id", prID, "error", err)
		return nil, "", errors.Wrap(err, "acquire PR lock", "pr_id", prID)
	}
	defer func() {
		if unlockErr := unlock(); unlockErr != nil {
			s.logger.Warn(ctx, "failed to unlock PR",
				"pr_id", prID, "error", unlockErr)
		}
	}()

	pr, err := s.prRepo.GetPR(ctx, prID)
	if err != nil {
		if errors.Is(err, errors.ErrNotFound) {
			s.logger.Warn(ctx, "PR not found for reassignment",
				"pr_id", prID, "error", err)
			return nil, "", errors.ErrNotFound
		}
		s.logger.Error(ctx, "failed to get PR for reassignment",
			"pr_id", prID, "error", err)
		return nil, "", errors.Wrap(err, "get PR for reassignment", "pr_id", prID)
	}

	if pr.Status == "MERGED" {
		s.logger.Warn(ctx, "attempt to reassign on merged PR", "pr_id", prID)
		return nil, "", errors.ErrPRMerged
	}

	if !s.isUserAssigned(pr.AssignedReviewers, oldUserID) {
		s.logger.Warn(ctx, "reviewer not assigned to PR",
			"pr_id", prID, "old_user_id", oldUserID)
		return nil, "", errors.ErrNotAssigned
	}

	oldUserTeam, err := s.userRepo.GetUserTeam(ctx, oldUserID)
	if err != nil {
		if errors.Is(err, errors.ErrNotFound) {
			s.logger.Warn(ctx, "old reviewer team not found",
				"old_user_id", oldUserID, "error", err)
			return nil, "", errors.ErrNotFound
		}
		s.logger.Error(ctx, "failed to get old reviewer team",
			"old_user_id", oldUserID, "error", err)
		return nil, "", errors.Wrap(err, "get old reviewer team", "old_user_id", oldUserID)
	}

	excludeUsers := append(pr.AssignedReviewers, pr.AuthorID)
	availableReplacements, err := s.userRepo.GetActiveTeamMembers(ctx, oldUserTeam, excludeUsers)
	if err != nil {
		s.logger.Error(ctx, "failed to get available replacements",
			"team_name", oldUserTeam, "error", err)
		return nil, "", errors.Wrap(err, "get active team members", "team_name", oldUserTeam)
	}

	if len(availableReplacements) == 0 {
		s.logger.Warn(ctx, "no replacement candidates found",
			"team_name", oldUserTeam, "excluded_users", excludeUsers)
		return nil, "", errors.ErrNoCandidate
	}

	newReviewer := s.selectReplacement(availableReplacements)

	newReviewers := s.replaceReviewer(pr.AssignedReviewers, oldUserID, newReviewer.UserID)

	if err := s.prRepo.UpdatePRReviewers(ctx, prID, newReviewers); err != nil {
		s.logger.Error(ctx, "failed to update PR reviewers",
			"pr_id", prID, "error", err)
		return nil, "", errors.Wrap(err, "update PR reviewers", "pr_id", prID)
	}

	updatedPR, err := s.prRepo.GetPR(ctx, prID)
	if err != nil {
		if errors.Is(err, errors.ErrNotFound) {
			s.logger.Error(ctx, "updated PR not found after reassignment",
				"pr_id", prID, "error", err)
			return nil, "", errors.ErrNotFound
		}
		s.logger.Error(ctx, "failed to get updated PR after reassignment",
			"pr_id", prID, "error", err)
		return nil, "", errors.Wrap(err, "get updated PR after reassignment", "pr_id", prID)
	}

	s.logger.Info(ctx, "reviewer reassigned successfully",
		"pr_id", prID,
		"old_reviewer", oldUserID,
		"new_reviewer", newReviewer.UserID,
		"duration_ms", time.Since(startTime).Milliseconds())

	return updatedPR, newReviewer.UserID, nil
}

func (s *ReviewerService) GetUserReviewPRs(ctx context.Context, userID string) ([]models.PullRequestShort, error) {
	if userID == "" {
		return nil, errors.ErrInvalidInput
	}
	return s.prRepo.GetUserReviewPRs(ctx, userID)
}

func (s *ReviewerService) validateTeam(team *models.Team) error {
	if team == nil {
		return errors.ErrInvalidInput
	}

	if team.TeamName == "" {
		return errors.NewDomainError("INVALID_INPUT", "team name cannot be empty", nil)
	}

	if len(team.Members) == 0 {
		return errors.ErrTeamMustHaveMembers
	}

	seen := make(map[string]bool)
	for _, member := range team.Members {
		if seen[member.UserID] {
			return errors.ErrDuplicateUserID
		}
		seen[member.UserID] = true
	}

	return nil
}

func (s *ReviewerService) selectReviewers(available []models.User, max int) []string {
	if len(available) == 0 {
		return []string{}
	}

	count := min(len(available), max)
	reviewers := make([]string, count)

	shuffled := make([]models.User, len(available))
	copy(shuffled, available)
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	r.Shuffle(len(shuffled), func(i, j int) {
		shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
	})

	for i := 0; i < count; i++ {
		reviewers[i] = shuffled[i].UserID
	}

	return reviewers
}

func (s *ReviewerService) isUserAssigned(reviewers []string, userID string) bool {
	for _, reviewer := range reviewers {
		if reviewer == userID {
			return true
		}
	}
	return false
}

func (s *ReviewerService) selectReplacement(available []models.User) models.User {
	if len(available) == 0 {
		return models.User{}
	}
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	return available[r.Intn(len(available))]
}

func (s *ReviewerService) replaceReviewer(reviewers []string, oldID, newID string) []string {
	result := make([]string, len(reviewers))
	for i, reviewer := range reviewers {
		if reviewer == oldID {
			result[i] = newID
		} else {
			result[i] = reviewer
		}
	}
	return result
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
