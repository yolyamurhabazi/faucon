package store

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type repositoryStub struct {
	page       CatalogPage
	product    Product
	categories []Category
	err        error
	query      CatalogQuery
}

func (stub *repositoryStub) List(_ context.Context, query CatalogQuery) (CatalogPage, error) {
	stub.query = query
	return stub.page, stub.err
}
func (stub *repositoryStub) FindPublic(context.Context, string, string) (Product, error) {
	return stub.product, stub.err
}
func (stub *repositoryStub) Categories(context.Context, string) ([]Category, error) {
	return stub.categories, stub.err
}
func testHandler(repository Repository) *Handler {
	return NewHandler(repository, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestListReturnsValidatedFiltersAndPagination(t *testing.T) {
	stub := &repositoryStub{page: CatalogPage{Items: []Product{}, Page: PageMetadata{CurrentPage: 2, LastPage: 2, PerPage: 12, Total: 13}}}
	mux := http.NewServeMux()
	testHandler(stub).RegisterRoutes(mux)
	request := httptest.NewRequest(http.MethodGet, "/api/v3/products?search=python&category=books&type=virtual&pricing=paid&availability=in_stock&sort=price_low&page=2", nil)
	request.Header.Set("Accept-Language", "fr-FR,fr;q=0.9")
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"api_version":"v3"`) {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if stub.query.Search != "python" || stub.query.Category != "books" || stub.query.ProductType != "virtual" || stub.query.Pricing != "paid" || stub.query.Availability != "in_stock" || stub.query.Sort != "price_low" || stub.query.Page != 2 || stub.query.Locale != "fr-fr" {
		t.Fatalf("query=%#v", stub.query)
	}
}
func TestListRejectsUnknownFilter(t *testing.T) {
	mux := http.NewServeMux()
	testHandler(&repositoryStub{}).RegisterRoutes(mux)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/products?type=secret", nil))
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}
func TestShowHidesMissingProduct(t *testing.T) {
	mux := http.NewServeMux()
	testHandler(&repositoryStub{err: ErrNotFound}).RegisterRoutes(mux)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/products/private", nil))
	if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), `"code":"not_found"`) {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}
func TestHandlerDoesNotLeakRepositoryError(t *testing.T) {
	mux := http.NewServeMux()
	testHandler(&repositoryStub{err: errors.New("database details")}).RegisterRoutes(mux)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/products", nil))
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "database details") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}
