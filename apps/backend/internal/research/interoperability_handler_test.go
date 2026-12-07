package research

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type interoperabilityRepositoryStub struct {
	repositoryStub
	oaiRecords []OAIRecord
	earliest   time.Time
	oaiQuery   OAIQuery
	oaiErr     error
}

func (stub *interoperabilityRepositoryStub) ListOAI(_ context.Context, query OAIQuery) ([]OAIRecord, error) {
	stub.oaiQuery = query
	return stub.oaiRecords, stub.oaiErr
}

func (stub *interoperabilityRepositoryStub) EarliestOAIDatestamp(_ context.Context) (time.Time, error) {
	return stub.earliest, stub.oaiErr
}

func TestResearchCitationFormatsAreDownloadable(t *testing.T) {
	publishedAt := time.Date(2026, time.August, 19, 12, 0, 0, 0, time.UTC)
	repository := &interoperabilityRepositoryStub{repositoryStub: repositoryStub{record: Record{
		PublicID:    "38b25839-9209-47af-a34f-ecfc0f25ea87",
		Slug:        "preuve-scientifique",
		URL:         "https://lms.example.test/research/38b25839-9209-47af-a34f-ecfc0f25ea87/preuve-scientifique",
		Type:        "journal_article",
		Title:       "Preuve {scientifique}",
		Abstract:    "Résumé vérifiable",
		Language:    "fr",
		PublishedAt: &publishedAt,
		Contributors: []Contributor{{
			DisplayName: "Aubin Murhaba", GivenName: "Aubin", FamilyName: "Murhaba", Role: "author",
		}},
		Identifiers: []Identifier{{Scheme: "doi", Value: "10.1000/example"}},
	}}}
	handler := NewHandler(repository, slog.New(slog.NewTextHandler(io.Discard, nil))).
		ConfigureInteroperability("https://lms.example.test", "LMS Research", "research@example.test")
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	tests := []struct {
		format      string
		contentType string
		body        string
	}{
		{format: "bib", contentType: "application/x-bibtex", body: "doi = {10.1000/example}"},
		{format: "ris", contentType: "application/x-research-info-systems", body: "AU  - Aubin Murhaba"},
		{format: "json", contentType: "application/vnd.citationstyles.csl+json", body: `"DOI": "10.1000/example"`},
	}
	for _, test := range tests {
		t.Run(test.format, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/v3/research/38b25839-9209-47af-a34f-ecfc0f25ea87/citations/"+test.format, nil)
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)
			if response.Code != http.StatusOK {
				t.Fatalf("expected status 200, got %d: %s", response.Code, response.Body.String())
			}
			if !strings.HasPrefix(response.Header().Get("Content-Type"), test.contentType) {
				t.Fatalf("unexpected content type %q", response.Header().Get("Content-Type"))
			}
			if response.Header().Get("Content-Disposition") != `attachment; filename="preuve-scientifique.`+test.format+`"` {
				t.Fatalf("unexpected disposition %q", response.Header().Get("Content-Disposition"))
			}
			if !strings.Contains(response.Body.String(), test.body) {
				t.Fatalf("citation body does not contain %q: %s", test.body, response.Body.String())
			}
			if test.format == "json" {
				var payload map[string]any
				if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
					t.Fatalf("invalid CSL-JSON: %v", err)
				}
			}
		})
	}
}

func TestResearchOAIExposesDublinCoreAndPersistentDeletion(t *testing.T) {
	updatedAt := time.Date(2026, time.August, 20, 13, 45, 0, 0, time.UTC)
	repository := &interoperabilityRepositoryStub{
		earliest: time.Date(2025, time.January, 2, 3, 4, 5, 0, time.UTC),
		oaiRecords: []OAIRecord{{
			UpdatedAt: updatedAt,
			Record: Record{
				PublicID: "38b25839-9209-47af-a34f-ecfc0f25ea87", Type: "journal_article", Status: "published",
				Title: "Recherche & innovation", Abstract: "Résumé", Language: "fr", PublicationDate: "2026-08-19",
				URL:          "https://lms.example.test/research/38b25839-9209-47af-a34f-ecfc0f25ea87/recherche",
				License:      License{Code: "CC-BY-4.0"},
				Contributors: []Contributor{{DisplayName: "Aubin Murhaba", Role: "author"}},
				Subjects:     []Subject{{Title: "Informatique"}}, Keywords: []string{"interopérabilité"},
				Identifiers: []Identifier{{Scheme: "doi", Value: "10.1000/example"}},
			},
		}, {
			UpdatedAt: updatedAt.Add(time.Minute),
			Record:    Record{PublicID: "c7fd3721-f820-4874-b086-d07ad0dfcbea", Type: "report", Status: "retracted", Title: "Retired"},
		}},
	}
	handler := NewHandler(repository, slog.New(slog.NewTextHandler(io.Discard, nil))).
		ConfigureInteroperability("https://lms.example.test", "LMS Research", "research@example.test")
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	request := httptest.NewRequest(http.MethodGet, "/oai/research?verb=ListRecords&metadataPrefix=oai_dc&set=journal_article&from=2026-01-01", nil)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", response.Code)
	}
	if repository.oaiQuery.Type != "journal_article" || repository.oaiQuery.From == nil {
		t.Fatalf("unexpected OAI query: %#v", repository.oaiQuery)
	}
	for _, expected := range []string{
		`<ListRecords>`,
		`<dc:title>Recherche &amp; innovation</dc:title>`,
		`<dc:creator>Aubin Murhaba</dc:creator>`,
		`<dc:identifier>DOI:10.1000/example</dc:identifier>`,
		`<header status="deleted">`,
	} {
		if !strings.Contains(response.Body.String(), expected) {
			t.Fatalf("OAI body does not contain %q: %s", expected, response.Body.String())
		}
	}
	decoder := xml.NewDecoder(strings.NewReader(response.Body.String()))
	for {
		if _, err := decoder.Token(); err != nil {
			if err == io.EOF {
				break
			}
			t.Fatalf("invalid OAI XML: %v", err)
		}
	}
}

func TestResearchOAIErrorsRemainProtocolResponses(t *testing.T) {
	repository := &interoperabilityRepositoryStub{earliest: time.Now().UTC()}
	handler := NewHandler(repository, slog.New(slog.NewTextHandler(io.Discard, nil)))
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	tests := []struct {
		url  string
		code string
	}{
		{url: "/oai/research?verb=Unknown", code: "badVerb"},
		{url: "/oai/research?verb=ListRecords&metadataPrefix=mods", code: "cannotDisseminateFormat"},
		{url: "/oai/research?verb=GetRecord&metadataPrefix=oai_dc&identifier=invalid", code: "idDoesNotExist"},
	}
	for _, test := range tests {
		request := httptest.NewRequest(http.MethodGet, test.url, nil)
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `code="`+test.code+`"`) {
			t.Fatalf("expected OAI error %s, got %d: %s", test.code, response.Code, response.Body.String())
		}
	}
}
