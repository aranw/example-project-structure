-- name: GetBookByID :one
SELECT
    b.id,
    b.title,
    b.isbn,
    b.published_at,
    b.price_cents,
    a.id   AS author_id,
    a.name AS author_name,
    a.bio  AS author_bio,
    g.id   AS genre_id,
    g.name AS genre_name,
    g.slug AS genre_slug
FROM books b
JOIN authors a ON a.id = b.author_id
JOIN genres  g ON g.id = b.genre_id
WHERE b.id = $1;

-- name: ListBooks :many
SELECT
    b.id,
    b.title,
    b.isbn,
    b.published_at,
    b.price_cents,
    a.id   AS author_id,
    a.name AS author_name,
    a.bio  AS author_bio,
    g.id   AS genre_id,
    g.name AS genre_name,
    g.slug AS genre_slug
FROM books b
JOIN authors a ON a.id = b.author_id
JOIN genres  g ON g.id = b.genre_id
WHERE
    (sqlc.narg('query')::text IS NULL OR b.title ILIKE '%' || sqlc.narg('query')::text || '%')
    AND (sqlc.narg('genre')::text IS NULL OR g.slug = sqlc.narg('genre')::text)
ORDER BY b.title
LIMIT $1 OFFSET $2;
