package resolvers

import (
	"math"
	"time"

	"github.com/photoview/photoview/api/graphql/models"
)

const tooManyLoginAttemptsStatus = "too many login attempts"

func blockedLoginResult(retryAfter time.Duration) *models.AuthorizeResult {
	return &models.AuthorizeResult{
		Success:           false,
		Status:            tooManyLoginAttemptsStatus,
		RetryAfterSeconds: int(math.Ceil(retryAfter.Seconds())),
	}
}
