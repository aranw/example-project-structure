package books

import (
	"context"
	"errors"
	"testing"

	"github.com/aranw/example-project-structure/internal/database/pgdb/pgdbtest"
)

const (
	seedAuthorID   = "1e08c36f-e7b3-439d-823a-75c7dc3d088a"
	seedGenreSciFi = "271271c3-a94e-4c63-87b8-209074ef0a1b"
	seedBookID     = "0aa41df2-6b25-4d2d-9304-6e84eec7be0b"
	extraGenreID   = "0a533d46-fb30-4a5b-863d-96f26c924d6b"
	extraBookID    = "656a5f30-9920-4db0-bc6d-288a86fa5309"
	unknownBookID  = "915f7704-109b-43d6-8154-749e8b47da6b"
)

func seedBook(t *testing.T) {
	t.Helper()
	pgdbtest.Exec(t,
		`INSERT INTO authors (id, name, bio) VALUES ($1, $2, $3)`,
		seedAuthorID, "Ursula K. Le Guin", "SF/fantasy author")
	pgdbtest.Exec(t,
		`INSERT INTO genres (id, name, slug) VALUES ($1, $2, $3)`,
		seedGenreSciFi, "Science Fiction", "science-fiction")
	pgdbtest.Exec(t,
		`INSERT INTO books (id, title, isbn, published_at, price_cents, author_id, genre_id)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		seedBookID, "The Left Hand of Darkness", "9780441478125", "1969-03-01", 1299,
		seedAuthorID, seedGenreSciFi)
}

func TestServiceGetByIDHydratesAuthorAndGenre(t *testing.T) {
	pg := pgdbtest.New(t)
	svc := &Service{Postgres: pg}
	seedBook(t)

	book, err := svc.GetByID(context.Background(), seedBookID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}

	if book.ID != seedBookID {
		t.Errorf("ID: got %q, want %q", book.ID, seedBookID)
	}
	if book.Title != "The Left Hand of Darkness" {
		t.Errorf("Title: got %q", book.Title)
	}
	if book.Author.Name != "Ursula K. Le Guin" {
		t.Errorf("Author.Name: got %q", book.Author.Name)
	}
	if book.Genre.Slug != "science-fiction" {
		t.Errorf("Genre.Slug: got %q", book.Genre.Slug)
	}
	if book.PublishedAt.Format("2006-01-02") != "1969-03-01" {
		t.Errorf("PublishedAt: got %s", book.PublishedAt)
	}
}

func TestServiceGetByIDReturnsNotFound(t *testing.T) {
	pg := pgdbtest.New(t)
	svc := &Service{Postgres: pg}

	_, err := svc.GetByID(context.Background(), unknownBookID)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("want ErrNotFound, got %v", err)
	}
}

func TestServiceListFiltersByQueryAndGenre(t *testing.T) {
	pg := pgdbtest.New(t)
	svc := &Service{Postgres: pg}
	seedBook(t)
	pgdbtest.Exec(t,
		`INSERT INTO genres (id, name, slug) VALUES ($1, $2, $3)`,
		extraGenreID, "Fantasy", "fantasy")
	pgdbtest.Exec(t,
		`INSERT INTO books (id, title, isbn, published_at, price_cents, author_id, genre_id)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		extraBookID, "A Wizard of Earthsea", "9780547773742", "1968-01-01", 999,
		seedAuthorID, extraGenreID)

	t.Run("no filters returns both", func(t *testing.T) {
		got, err := svc.List(context.Background(), ListParams{Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 {
			t.Errorf("len: got %d, want 2", len(got))
		}
	})

	t.Run("title substring", func(t *testing.T) {
		got, err := svc.List(context.Background(), ListParams{Query: "earthsea", Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].Title != "A Wizard of Earthsea" {
			t.Errorf("titles: %+v", got)
		}
	})

	t.Run("genre slug", func(t *testing.T) {
		got, err := svc.List(context.Background(), ListParams{Genre: "science-fiction", Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].Genre.Slug != "science-fiction" {
			t.Errorf("genre filter: %+v", got)
		}
	})

	t.Run("pagination offset", func(t *testing.T) {
		got, err := svc.List(context.Background(), ListParams{Limit: 1, Offset: 1})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 {
			t.Errorf("offset: got %d rows", len(got))
		}
	})
}
