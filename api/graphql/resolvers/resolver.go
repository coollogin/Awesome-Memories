package resolvers

import (
	"context"

	"github.com/photoview/photoview/api/loginlimit"
	"gorm.io/gorm"
)

//go:generate go tool github.com/99designs/gqlgen

type Resolver struct {
	database     *gorm.DB
	loginLimiter *loginlimit.Limiter
}

func NewRootResolver(db *gorm.DB, loginLimiter *loginlimit.Limiter) Resolver {
	return Resolver{
		database:     db,
		loginLimiter: loginLimiter,
	}
}

// DB returns a database instance that is tied to the given context
func (r *Resolver) DB(ctx context.Context) *gorm.DB {
	return r.database.WithContext(ctx)
}
