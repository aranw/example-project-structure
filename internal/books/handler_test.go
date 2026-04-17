package books

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	booksdb "github.com/aranw/example-project-structure/internal/database/books"
	"github.com/aranw/example-project-structure/internal/database/pgdb/pgdbtest"
	booksv1 "github.com/aranw/example-project-structure/pkg/gen/api/books/v1"
)

const (
	getAuthorID   = "179b0ecb-21ce-4b50-b6e8-2eba0a646a6a"
	getGenreID    = "9b476ec3-dcf5-46cb-84bf-f9d10e2fdb71"
	getBookID     = "fdb194c1-eca7-40f9-a888-db0246d51bb0"
	unknownBookID = "7bbc9f96-ab27-4422-88de-311eae4fd1d0"

	listAuthorID = "bf028bd2-9264-495e-863c-453f3e5edef7"
	listGenreID  = "f9559a68-1079-4989-aa74-231d44857661"
	fifthBookID  = "42720e1e-7b02-4d0a-9b9e-4d6423e8f8da"
	stoneBookID  = "7d2f81a5-cd42-4f9f-8c25-de7c6e08b2ba"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	pg := pgdbtest.New(t)
	svc := &booksdb.Service{Postgres: pg}
	h := NewHandler(svc)
	mux := http.NewServeMux()
	booksv1.HandlerFromMux(h, mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestGetBookReturnsHydratedJSON(t *testing.T) {
	srv := newTestServer(t)
	pgdbtest.Exec(t,
		`INSERT INTO authors (id, name, bio) VALUES ($1, $2, $3)`,
		getAuthorID, "Octavia E. Butler", "Kindred, Parable")
	pgdbtest.Exec(t,
		`INSERT INTO genres (id, name, slug) VALUES ($1, $2, $3)`,
		getGenreID, "Science Fiction", "science-fiction")
	pgdbtest.Exec(t,
		`INSERT INTO books (id, title, isbn, published_at, price_cents, author_id, genre_id)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		getBookID, "Kindred", "9780807083697", "1979-06-01", 1499,
		getAuthorID, getGenreID)

	resp, err := http.Get(srv.URL + "/books/" + getBookID)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d", resp.StatusCode)
	}

	var got booksv1.Book
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Title != "Kindred" {
		t.Errorf("title: %q", got.Title)
	}
	if got.Author.Name != "Octavia E. Butler" {
		t.Errorf("author: %q", got.Author.Name)
	}
	if got.Genre.Slug != "science-fiction" {
		t.Errorf("genre: %q", got.Genre.Slug)
	}
	if got.PublishedAt.Format("2006-01-02") != "1979-06-01" {
		t.Errorf("published_at: %s", got.PublishedAt)
	}
}

func TestGetBookReturns404ForUnknownID(t *testing.T) {
	srv := newTestServer(t)

	resp, err := http.Get(srv.URL + "/books/" + unknownBookID)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status: got %d, want 404", resp.StatusCode)
	}
}

func TestListBooksAppliesFilters(t *testing.T) {
	srv := newTestServer(t)
	pgdbtest.Exec(t,
		`INSERT INTO authors (id, name, bio) VALUES ($1, $2, $3)`,
		listAuthorID, "N. K. Jemisin", "")
	pgdbtest.Exec(t,
		`INSERT INTO genres (id, name, slug) VALUES ($1, $2, $3)`,
		listGenreID, "Fantasy", "fantasy")
	pgdbtest.Exec(t,
		`INSERT INTO books (id, title, isbn, published_at, price_cents, author_id, genre_id)
		 VALUES ($1, $2, $3, $4, $5, $6, $7),
		        ($8, $9, $10, $11, $12, $13, $14)`,
		fifthBookID, "The Fifth Season", "9780316229296", "2015-08-04", 1499, listAuthorID, listGenreID,
		stoneBookID, "The Stone Sky", "9780316229241", "2017-08-15", 1499, listAuthorID, listGenreID,
	)

	resp, err := http.Get(srv.URL + "/books?query=fifth&limit=5")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var got booksv1.BookList
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if len(got.Books) != 1 || got.Books[0].Title != "The Fifth Season" {
		t.Errorf("got %+v", got)
	}
	if got.Limit != 5 {
		t.Errorf("limit echo: got %d", got.Limit)
	}
}
