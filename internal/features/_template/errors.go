package __name__

import "github.com/raipod/lemma/internal/platform/httpx"

// Domain errors. List each one an operation can return in its httpx.Op.Errors.
var (
	ErrNotFound = httpx.NewDomainError(httpx.KindNotFound, "__name__ item not found")
)
