CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE authors (
    id   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    bio  TEXT NOT NULL DEFAULT ''
);

CREATE TABLE genres (
    id   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    slug TEXT NOT NULL UNIQUE
);

CREATE TABLE books (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title         TEXT NOT NULL,
    isbn          TEXT NOT NULL UNIQUE,
    published_at  DATE NOT NULL,
    price_cents   BIGINT NOT NULL,
    author_id     UUID NOT NULL REFERENCES authors(id),
    genre_id      UUID NOT NULL REFERENCES genres(id)
);

CREATE INDEX books_title_trgm_idx ON books USING gin (title gin_trgm_ops);
CREATE INDEX books_genre_id_idx   ON books (genre_id);
CREATE INDEX books_author_id_idx  ON books (author_id);
