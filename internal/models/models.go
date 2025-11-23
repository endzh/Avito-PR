package models

import "time"

type User struct {
	UserID   string
	Username string
	TeamName string
	IsActive bool
}

type Team struct {
	TeamName string
	Members  []User
}

type PullRequest struct {
	PullRequestID     string
	PullRequestName   string
	AuthorID          string
	Status            string
	AssignedReviewers []string
	CreatedAt         time.Time
	MergedAt          *time.Time
}

type PullRequestShort struct {
	PullRequestID   string
	PullRequestName string
	AuthorID        string
	Status          string
}
