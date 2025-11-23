package errors

import (
	"errors"
	"fmt"
)

var (
	ErrTeamExists          = errors.New("team already exists")
	ErrPRExists            = errors.New("PR already exists")
	ErrPRMerged            = errors.New("PR is already merged")
	ErrNotAssigned         = errors.New("reviewer is not assigned to this PR")
	ErrNoCandidate         = errors.New("no active replacement candidate in team")
	ErrNotFound            = errors.New("resource not found")
	ErrInvalidInput        = errors.New("invalid input")
	ErrSelfReview          = errors.New("cannot assign self as reviewer")
	ErrUnauthorized        = errors.New("unauthorized access")
	ErrForbidden           = errors.New("forbidden")
	ErrDuplicateUserID     = errors.New("duplicate user_id in team")
	ErrTeamMustHaveMembers = errors.New("team must have at least one member")
)

type DomainError struct {
	Code    string
	Message string
	Err     error
	Context map[string]interface{}
}

func (e *DomainError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %s", e.Message, e.Err.Error())
	}
	return e.Message
}

func (e *DomainError) Unwrap() error {
	return e.Err
}

func NewDomainError(code, message string, err error) *DomainError {
	return &DomainError{
		Code:    code,
		Message: message,
		Err:     err,
	}
}

func Wrap(err error, message string, args ...interface{}) error {
	if err == nil {
		return nil
	}

	context := make(map[string]interface{})
	for i := 0; i < len(args); i += 2 {
		if i+1 < len(args) {
			key, ok := args[i].(string)
			if ok {
				context[key] = args[i+1]
			}
		}
	}

	msg := message
	if len(context) > 0 {
		var parts []string
		if teamName, ok := context["team_name"].(string); ok && teamName != "" {
			parts = append(parts, teamName)
		}
		if userID, ok := context["user_id"].(string); ok && userID != "" {
			parts = append(parts, userID)
		}
		if prID, ok := context["pr_id"].(string); ok && prID != "" {
			parts = append(parts, prID)
		}

		if len(parts) > 0 {
			msg = fmt.Sprintf("%s %s", message, parts[0])
		}
	}

	return &DomainError{
		Code:    getErrorCode(err),
		Message: msg,
		Err:     err,
		Context: context,
	}
}

func Is(err, target error) bool {
	return errors.Is(err, target)
}

func As(err error, target interface{}) bool {
	return errors.As(err, target)
}

func GetCode(err error) string {
	var domainErr *DomainError
	if errors.As(err, &domainErr) {
		return domainErr.Code
	}
	return "UNKNOWN_ERROR"
}

func getErrorCode(err error) string {
	switch {
	case errors.Is(err, ErrTeamExists):
		return "TEAM_EXISTS"
	case errors.Is(err, ErrPRExists):
		return "PR_EXISTS"
	case errors.Is(err, ErrPRMerged):
		return "PR_MERGED"
	case errors.Is(err, ErrNotAssigned):
		return "NOT_ASSIGNED"
	case errors.Is(err, ErrNoCandidate):
		return "NO_CANDIDATE"
	case errors.Is(err, ErrNotFound):
		return "NOT_FOUND"
	case errors.Is(err, ErrInvalidInput):
		return "INVALID_INPUT"
	case errors.Is(err, ErrUnauthorized):
		return "UNAUTHORIZED"
	case errors.Is(err, ErrForbidden):
		return "FORBIDDEN"
	default:
		return "INTERNAL_ERROR"
	}
}
