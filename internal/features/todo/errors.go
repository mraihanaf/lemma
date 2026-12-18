package todo

import "github.com/raipod/lemma/internal/platform/httpx"

// Domain errors. List each one an operation can return in its httpx.Op.Errors.
var (
	ErrNotFound   = httpx.NewDomainError(httpx.KindNotFound, "todo not found")
	ErrBlankTitle = httpx.NewDomainError(httpx.KindInvalid, "title must not be blank")
)
