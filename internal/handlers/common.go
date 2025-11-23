package handlers

import (
	"avito/internal/errors"
	"avito/internal/logger"
	"net/http"

	"github.com/gin-gonic/gin"
)

type Logger = logger.Logger

type CreateTeamRequest struct {
	TeamName string          `json:"team_name" binding:"required"`
	Members  []TeamMemberReq `json:"members" binding:"required,min=1"`
}

type TeamMemberReq struct {
	UserID   string `json:"user_id" binding:"required"`
	Username string `json:"username" binding:"required"`
	IsActive bool   `json:"is_active"`
}

type SetUserActiveRequest struct {
	UserID   string `json:"user_id" binding:"required"`
	IsActive bool   `json:"is_active"`
}

type CreatePRRequest struct {
	PullRequestID   string `json:"pull_request_id" binding:"required"`
	PullRequestName string `json:"pull_request_name" binding:"required"`
	AuthorID        string `json:"author_id" binding:"required"`
}

type MergePRRequest struct {
	PullRequestID string `json:"pull_request_id" binding:"required"`
}

type ReassignReviewerRequest struct {
	PullRequestID string `json:"pull_request_id" binding:"required"`
	OldUserID     string `json:"old_reviewer_id" binding:"required"`
}

func ValidateRequest(c *gin.Context, req interface{}) bool {
	if err := c.ShouldBindJSON(req); err != nil {
		RespondWithError(c, http.StatusBadRequest, "INVALID_INPUT", err.Error())
		return false
	}
	return true
}

func handleServiceError(c *gin.Context, err error) {
	if err == nil {
		return
	}

	var domainErr *errors.DomainError
	if errors.As(err, &domainErr) {
		code := errors.GetCode(err)
		statusCode := getHTTPStatusCode(code)
		RespondWithError(c, statusCode, code, domainErr.Message)
		return
	}

	switch {
	case errors.Is(err, errors.ErrTeamExists):
		RespondWithError(c, http.StatusBadRequest, "TEAM_EXISTS", "team_name already exists")
	case errors.Is(err, errors.ErrPRExists):
		RespondWithError(c, http.StatusConflict, "PR_EXISTS", "PR id already exists")
	case errors.Is(err, errors.ErrPRMerged):
		RespondWithError(c, http.StatusConflict, "PR_MERGED", "cannot reassign on merged PR")
	case errors.Is(err, errors.ErrNotAssigned):
		RespondWithError(c, http.StatusConflict, "NOT_ASSIGNED", "reviewer is not assigned to this PR")
	case errors.Is(err, errors.ErrNoCandidate):
		RespondWithError(c, http.StatusConflict, "NO_CANDIDATE", "no active replacement candidate in team")
	case errors.Is(err, errors.ErrNotFound):
		RespondWithError(c, http.StatusNotFound, "NOT_FOUND", "resource not found")
	case errors.Is(err, errors.ErrInvalidInput):
		RespondWithError(c, http.StatusBadRequest, "INVALID_INPUT", "invalid input")
	default:
		RespondWithError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
	}
}

func RespondWithError(c *gin.Context, statusCode int, code, message string) {
	c.JSON(statusCode, gin.H{
		"error": gin.H{
			"code":    code,
			"message": message,
		},
	})
}

func getHTTPStatusCode(errorCode string) int {
	switch errorCode {
	case "TEAM_EXISTS", "PR_EXISTS", "PR_MERGED", "NOT_ASSIGNED", "NO_CANDIDATE":
		return http.StatusConflict
	case "NOT_FOUND":
		return http.StatusNotFound
	case "INVALID_INPUT":
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}

