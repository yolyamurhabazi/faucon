package operations

import (
	"context"
	"net/http"
	"time"
)

func timeLimitedContext(request *http.Request, timeout time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(request.Context(), timeout)
}
