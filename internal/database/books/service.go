package books

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/aranw/example-project-structure/internal/database/pgdb"
	"github.com/aranw/example-project-structure/internal/database/pgdb/dbgen"
)

var ErrNotFound = errors.New("book not found")

type Book struct {
	ID          string
	Title       string
	ISBN        string
	PublishedAt time.Time
	PriceCents  int64
	Author      Author
	Genre       Genre
}

type Author struct {
	ID   string
	Name string
	Bio  string
}

type Genre struct {
	ID   string
	Name string
	Slug string
}

type ListParams struct {
	Query  string
	Genre  string
	Limit  int32
	Offset int32
}

type Service struct {
	Postgres *pgdb.Postgres
}

func (s *Service) GetByID(ctx context.Context, id string) (*Book, error) {
	uuid, err := parseUUID(id)
	if err != nil {
		return nil, err
	}

	var book *Book
	err = s.Postgres.Queries(ctx, func(ctx context.Context, q *dbgen.Queries) error {
		row, err := q.GetBookByID(ctx, uuid)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		b := bookFromGetRow(row)
		book = &b
		return nil
	})
	if err != nil {
		return nil, err
	}
	return book, nil
}

func (s *Service) List(ctx context.Context, p ListParams) ([]Book, error) {
	var books []Book
	err := s.Postgres.Queries(ctx, func(ctx context.Context, q *dbgen.Queries) error {
		rows, err := q.ListBooks(ctx, dbgen.ListBooksParams{
			Limit:  p.Limit,
			Offset: p.Offset,
			Query:  optText(p.Query),
			Genre:  optText(p.Genre),
		})
		if err != nil {
			return err
		}
		books = make([]Book, 0, len(rows))
		for _, r := range rows {
			books = append(books, bookFromListRow(r))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return books, nil
}

func parseUUID(s string) (pgtype.UUID, error) {
	var u pgtype.UUID
	if err := u.Scan(s); err != nil {
		return u, fmt.Errorf("invalid uuid %q: %w", s, err)
	}
	return u, nil
}

func optText(s string) pgtype.Text {
	if s == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: s, Valid: true}
}

func uuidString(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	b := u.Bytes
	const hex = "0123456789abcdef"
	out := make([]byte, 36)
	j := 0
	for i := 0; i < 16; i++ {
		if i == 4 || i == 6 || i == 8 || i == 10 {
			out[j] = '-'
			j++
		}
		out[j] = hex[b[i]>>4]
		out[j+1] = hex[b[i]&0x0f]
		j += 2
	}
	return string(out)
}

func bookFromGetRow(r dbgen.GetBookByIDRow) Book {
	return Book{
		ID:          uuidString(r.ID),
		Title:       r.Title,
		ISBN:        r.Isbn,
		PublishedAt: r.PublishedAt.Time,
		PriceCents:  r.PriceCents,
		Author: Author{
			ID:   uuidString(r.AuthorID),
			Name: r.AuthorName,
			Bio:  r.AuthorBio,
		},
		Genre: Genre{
			ID:   uuidString(r.GenreID),
			Name: r.GenreName,
			Slug: r.GenreSlug,
		},
	}
}

func bookFromListRow(r dbgen.ListBooksRow) Book {
	return Book{
		ID:          uuidString(r.ID),
		Title:       r.Title,
		ISBN:        r.Isbn,
		PublishedAt: r.PublishedAt.Time,
		PriceCents:  r.PriceCents,
		Author: Author{
			ID:   uuidString(r.AuthorID),
			Name: r.AuthorName,
			Bio:  r.AuthorBio,
		},
		Genre: Genre{
			ID:   uuidString(r.GenreID),
			Name: r.GenreName,
			Slug: r.GenreSlug,
		},
	}
}
