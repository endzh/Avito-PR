package handlers

import (
	"avito/internal/models"
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
)

type TeamHandler struct {
	service TeamService
	logger  Logger
}

type TeamService interface {
	CreateTeam(ctx context.Context, team *models.Team) (*models.Team, error)
	GetTeam(ctx context.Context, teamName string) (*models.Team, error)
}

func NewTeamHandler(service TeamService, logger Logger) *TeamHandler {
	return &TeamHandler{
		service: service,
		logger:  logger,
	}
}

func (h *TeamHandler) CreateTeam(c *gin.Context) {
	var req CreateTeamRequest
	if !ValidateRequest(c, &req) {
		return
	}

	team := &models.Team{
		TeamName: req.TeamName,
		Members:  make([]models.User, len(req.Members)),
	}

	for i, member := range req.Members {
		team.Members[i] = models.User{
			UserID:   member.UserID,
			Username: member.Username,
			IsActive: member.IsActive,
		}
	}

	ctx := c.Request.Context()
	createdTeam, err := h.service.CreateTeam(ctx, team)
	if err != nil {
		h.logger.Error(ctx, "failed to create team",
			"team_name", team.TeamName, "error", err)
		handleServiceError(c, err)
		return
	}

	h.logger.Info(ctx, "team created successfully via API",
		"team_name", team.TeamName, "member_count", len(team.Members))

	c.JSON(http.StatusCreated, gin.H{"team": createdTeam})
}

func (h *TeamHandler) GetTeam(c *gin.Context) {
	teamName := c.Query("team_name")
	if teamName == "" {
		h.logger.Warn(c.Request.Context(), "missing team_name parameter")
		RespondWithError(c, http.StatusBadRequest, "MISSING_PARAM", "team_name is required")
		return
	}

	ctx := c.Request.Context()
	team, err := h.service.GetTeam(ctx, teamName)
	if err != nil {
		h.logger.Warn(ctx, "team not found", "team_name", teamName, "error", err)
		handleServiceError(c, err)
		return
	}

	h.logger.Debug(ctx, "team retrieved successfully", "team_name", teamName)
	c.JSON(http.StatusOK, team)
}
