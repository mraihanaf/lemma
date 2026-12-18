package __name__

import (
	"strconv"

	rediscache "github.com/raipod/lemma/internal/platform/redis"
)

func itemKey(id int64) rediscache.Key {
	return rediscache.NewKey("__name__", strconv.FormatInt(id, 10))
}
