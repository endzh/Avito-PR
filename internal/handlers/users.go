package handlers

import (
	"avito/internal/models"
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
)

type UserHandler struct {
	service UserService
	logger  Logger
}

type UserService interface {
	UpdateUserActivity(ctx context.Context, userID string, isActive bool) (*models.User, error)
	GetUserReviewPRs(ctx context.Context, userID string) ([]models.PullRequestShort, error)
}

func NewUserHandler(service UserService, logger Logger) *UserHandler {
	return &UserHandler{
		service: service,
		logger:  logger,
	}
}

func (h *UserHandler) UpdateUserActivity(c *gin.Context) {
	var req SetUserActiveRequest
	if !ValidateRequest(c, &req) {
		return
	}

	ctx := c.Request.Context()

	h.logger.Info(ctx, "get data", req)

	user, err := h.service.UpdateUserActivity(ctx, req.UserID, req.IsActive)
	if err != nil {
		h.logger.Error(ctx, "failed to update user activity",
			"user_id", req.UserID, "is_active", req.IsActive, "error", err)
		handleServiceError(c, err)
		return
	}

	h.logger.Info(ctx, "user activity updated via API",
		"user_id", req.UserID, "is_active", req.IsActive)

	c.JSON(http.StatusOK, gin.H{"user": user})
}

func (h *UserHandler) GetUserReviewPRs(c *gin.Context) {
	userID := c.Query("user_id")
	if userID == "" {
		h.logger.Warn(c.Request.Context(), "missing user_id parameter")
		RespondWithError(c, http.StatusBadRequest, "MISSING_PARAM", "user_id is required")
		return
	}

	ctx := c.Request.Context()
	prs, err := h.service.GetUserReviewPRs(ctx, userID)
	if err != nil {
		h.logger.Error(ctx, "failed to get user review PRs",
			"user_id", userID, "error", err)
		handleServiceError(c, err)
		return
	}

	h.logger.Debug(ctx, "user review PRs retrieved successfully",
		"user_id", userID, "pr_count", len(prs))

	c.JSON(http.StatusOK, gin.H{
		"user_id":       userID,
		"pull_requests": prs,
	})
}
