package todo

import (
	"strconv"

	rediscache "github.com/raipod/lemma/internal/platform/redis"
)

func todoKey(id int64) rediscache.Key {
	return rediscache.NewKey("todo", strconv.FormatInt(id, 10))
}
