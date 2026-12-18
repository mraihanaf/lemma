-- name: CreateTodo :one
INSERT INTO todo (title) VALUES (@title) RETURNING *;

-- name: GetTodo :one
SELECT * FROM todo WHERE id = @id;

-- name: ListTodos :many
SELECT * FROM todo
WHERE id > @after_id
  AND (sqlc.narg('done')::boolean IS NULL OR done = sqlc.narg('done')::boolean)
ORDER BY id
LIMIT @page_size;

-- name: UpdateTodo :one
UPDATE todo SET
  title      = COALESCE(sqlc.narg('title')::text, title),
  done       = COALESCE(sqlc.narg('done')::boolean, done),
  updated_at = now()
WHERE id = @id
RETURNING *;

-- name: DeleteTodo :execrows
DELETE FROM todo WHERE id = @id;
