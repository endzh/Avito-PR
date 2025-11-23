package seed

import (
	"avito/internal/models"
	"avito/internal/service"
	"context"
	"fmt"
)

func SeedData(ctx context.Context, reviewerService *service.ReviewerService) error {
	teams := []struct {
		teamName string
		members  []models.User
	}{
		{
			teamName: "backend",
			members: []models.User{
				{UserID: "u1", Username: "Alice", IsActive: true},
				{UserID: "u2", Username: "Bob", IsActive: true},
				{UserID: "u3", Username: "Charlie", IsActive: true},
				{UserID: "u4", Username: "Diana", IsActive: true},
			},
		},
		{
			teamName: "frontend",
			members: []models.User{
				{UserID: "u5", Username: "Eve", IsActive: true},
				{UserID: "u6", Username: "Frank", IsActive: true},
				{UserID: "u7", Username: "Grace", IsActive: true},
			},
		},
		{
			teamName: "devops",
			members: []models.User{
				{UserID: "u8", Username: "Henry", IsActive: true},
				{UserID: "u9", Username: "Ivy", IsActive: true},
				{UserID: "u10", Username: "Jack", IsActive: false},
			},
		},
	}

	for _, teamData := range teams {
		team := &models.Team{
			TeamName: teamData.teamName,
			Members:  teamData.members,
		}

		_, err := reviewerService.CreateTeam(ctx, team)
		if err != nil {
			fmt.Printf("Team %s: %v (might already exist)\n", teamData.teamName, err)
		} else {
			fmt.Printf("✓ Created team: %s with %d members\n", teamData.teamName, len(teamData.members))
		}
	}

	prs := []struct {
		prID   string
		prName string
		author string
	}{
		{prID: "pr-1001", prName: "Add user authentication", author: "u1"},
		{prID: "pr-1002", prName: "Implement search feature", author: "u2"},
		{prID: "pr-1003", prName: "Fix bug in payment processing", author: "u3"},
		{prID: "pr-1004", prName: "Update API documentation", author: "u5"},
		{prID: "pr-1005", prName: "Add unit tests", author: "u6"},
	}

	for _, prData := range prs {
		_, err := reviewerService.CreatePR(ctx, prData.prID, prData.prName, prData.author)
		if err != nil {
			fmt.Printf("PR %s: %v (might already exist)\n", prData.prID, err)
		} else {
			fmt.Printf("✓ Created PR: %s (%s) by %s\n", prData.prID, prData.prName, prData.author)
		}
	}

	_, err := reviewerService.MergePR(ctx, "pr-1001")
	if err != nil {
		fmt.Printf("Merge PR pr-1001: %v (might already be merged)\n", err)
	} else {
		fmt.Printf("✓ Merged PR: pr-1001\n")
	}

	_, err = reviewerService.UpdateUserActivity(ctx, "u4", false)
	if err != nil {
		fmt.Printf("Deactivate user u4: %v\n", err)
	} else {
		fmt.Printf("✓ Deactivated user: u4\n")
	}

	fmt.Println("\n✓ Seed data generation completed!")
	return nil
}
