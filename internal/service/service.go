package service

import (
	"avito/internal/logger"
	"avito/internal/store"
)

type Logger = logger.Logger

type TeamRepository = store.TeamRepository

type UserRepository = store.UserRepository

type PRRepository = store.PRRepository

type TransactionManager = store.TransactionManager

type LockManager = store.LockManager

type QueryBuilder = store.QueryBuilder

type AuthorizationService = store.AuthorizationService
