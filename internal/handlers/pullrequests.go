package handlers

import (
	"avito/internal/models"
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
)

type PRHandler struct {
	service PRService
	logger  Logger
}

type PRService interface {
	CreatePR(ctx context.Context, prID, prName, authorID string) (*models.PullRequest, error)
	MergePR(ctx context.Context, prID string) (*models.PullRequest, error)
	ReassignReviewer(ctx context.Context, prID, oldUserID string) (*models.PullRequest, string, error)
}

func NewPRHandler(service PRService, logger Logger) *PRHandler {
	return &PRHandler{
		service: service,
		logger:  logger,
	}
}

func (h *PRHandler) CreatePR(c *gin.Context) {
	var req CreatePRRequest
	if !ValidateRequest(c, &req) {
		return
	}

	ctx := c.Request.Context()
	pr, err := h.service.CreatePR(ctx, req.PullRequestID, req.PullRequestName, req.AuthorID)
	if err != nil {
		h.logger.Error(ctx, "failed to create PR",
			"pr_id", req.PullRequestID, "author_id", req.AuthorID, "error", err)
		handleServiceError(c, err)
		return
	}

	h.logger.Info(ctx, "PR created successfully via API",
		"pr_id", req.PullRequestID, "author_id", req.AuthorID)

	c.JSON(http.StatusCreated, gin.H{"pr": pr})
}

func (h *PRHandler) MergePR(c *gin.Context) {
	var req MergePRRequest
	if !ValidateRequest(c, &req) {
		return
	}

	ctx := c.Request.Context()
	pr, err := h.service.MergePR(ctx, req.PullRequestID)
	if err != nil {
		h.logger.Error(ctx, "failed to merge PR",
			"pr_id", req.PullRequestID, "error", err)
		handleServiceError(c, err)
		return
	}

	h.logger.Info(ctx, "PR merged successfully via API",
		"pr_id", req.PullRequestID)

	c.JSON(http.StatusOK, gin.H{"pr": pr})
}

func (h *PRHandler) ReassignReviewer(c *gin.Context) {
	var req ReassignReviewerRequest
	if !ValidateRequest(c, &req) {
		return
	}

	ctx := c.Request.Context()
	pr, newUserID, err := h.service.ReassignReviewer(ctx, req.PullRequestID, req.OldUserID)
	if err != nil {
		h.logger.Error(ctx, "failed to reassign reviewer",
			"pr_id", req.PullRequestID, "old_user_id", req.OldUserID, "error", err)
		handleServiceError(c, err)
		return
	}

	h.logger.Info(ctx, "reviewer reassigned successfully via API",
		"pr_id", req.PullRequestID, "old_user_id", req.OldUserID, "new_user_id", newUserID)

	c.JSON(http.StatusOK, gin.H{
		"pr":          pr,
		"replaced_by": newUserID,
	})
}

