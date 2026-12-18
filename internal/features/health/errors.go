package health

import "github.com/raipod/lemma/internal/platform/httpx"

// Domain errors. List each one an operation can return in its httpx.Op.Errors.
var (
	ErrUnavailable = httpx.NewDomainError(httpx.KindUnavailable, "a dependency is unavailable")
)
