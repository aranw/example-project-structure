package books

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"

	booksdb "github.com/aranw/example-project-structure/internal/database/books"
	booksv1 "github.com/aranw/example-project-structure/pkg/gen/api/books/v1"
)

type Handler struct {
	service *booksdb.Service
}

func NewHandler(service *booksdb.Service) *Handler {
	return &Handler{service: service}
}

var _ booksv1.ServerInterface = (*Handler)(nil)

func (h *Handler) GetBook(w http.ResponseWriter, r *http.Request, id booksv1.UUID) {
	book, err := h.service.GetByID(r.Context(), id.String())
	if errors.Is(err, booksdb.ErrNotFound) {
		writeError(w, http.StatusNotFound, "book not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, toAPIBook(*book))
}

func (h *Handler) ListBooks(w http.ResponseWriter, r *http.Request, params booksv1.ListBooksParams) {
	p := booksdb.ListParams{
		Limit:  50,
		Offset: 0,
	}
	if params.Query != nil {
		p.Query = *params.Query
	}
	if params.Genre != nil {
		p.Genre = *params.Genre
	}
	if params.Limit != nil {
		p.Limit = int32(*params.Limit)
	}
	if params.Offset != nil {
		p.Offset = int32(*params.Offset)
	}

	books, err := h.service.List(r.Context(), p)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	out := booksv1.BookList{
		Limit:  int(p.Limit),
		Offset: int(p.Offset),
		Books:  make([]booksv1.Book, 0, len(books)),
	}
	for _, b := range books {
		out.Books = append(out.Books, toAPIBook(b))
	}
	writeJSON(w, http.StatusOK, out)
}

func toAPIBook(b booksdb.Book) booksv1.Book {
	bio := b.Author.Bio
	return booksv1.Book{
		ID:          parseUUID(b.ID),
		Title:       b.Title,
		Isbn:        b.ISBN,
		PublishedAt: booksv1.Date{Time: b.PublishedAt},
		PriceCents:  b.PriceCents,
		Author: booksv1.Author{
			ID:   parseUUID(b.Author.ID),
			Name: b.Author.Name,
			Bio:  &bio,
		},
		Genre: booksv1.Genre{
			ID:   parseUUID(b.Genre.ID),
			Name: b.Genre.Name,
			Slug: b.Genre.Slug,
		},
	}
}

func parseUUID(s string) uuid.UUID {
	u, _ := uuid.Parse(s)
	return u
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, booksv1.Error{Message: msg})
}
