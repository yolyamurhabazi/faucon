package research

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5/pgtype"
)

var researchTypes = []string{
	"journal_article",
	"preprint",
	"book",
	"book_chapter",
	"thesis",
	"conference_paper",
	"report",
	"dataset",
}

var researchTypeLabels = map[string]string{
	"journal_article":  "Journal article",
	"preprint":         "Preprint",
	"book":             "Book",
	"book_chapter":     "Book chapter",
	"thesis":           "Thesis or dissertation",
	"conference_paper": "Conference paper",
	"report":           "Research report",
	"dataset":          "Dataset",
}

func (handler *Handler) citation(writer http.ResponseWriter, request *http.Request) {
	publicID := strings.TrimSpace(request.PathValue("publicID"))
	var identifier pgtype.UUID
	if err := identifier.Scan(publicID); err != nil || !identifier.Valid {
		http.NotFound(writer, request)
		return
	}

	format := strings.ToLower(strings.TrimSpace(request.PathValue("format")))
	if format != "bib" && format != "ris" && format != "json" {
		http.NotFound(writer, request)
		return
	}

	record, err := handler.repository.FindPublic(request.Context(), publicID, requestLocale(request))
	if errors.Is(err, ErrNotFound) {
		http.NotFound(writer, request)
		return
	}
	if err != nil {
		handler.internalError(writer, request, "render Research citation", err)
		return
	}

	body, contentType, extension, err := renderCitation(record, format)
	if err != nil {
		handler.internalError(writer, request, "encode Research citation", err)
		return
	}
	filename := safeCitationFilename(record.Slug, extension)
	writer.Header().Set("Content-Type", contentType+"; charset=utf-8")
	writer.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	writer.Header().Set("X-Content-Type-Options", "nosniff")
	writer.Header().Set("Cache-Control", "public, max-age=300")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(body)
}

func renderCitation(record Record, format string) ([]byte, string, string, error) {
	authors := citationAuthors(record)
	year := citationYear(record)
	doi := citationDOI(record)

	switch format {
	case "bib":
		entryType := "article"
		if record.Type == "book" || record.Type == "book_chapter" {
			entryType = "book"
		}
		key := citationKey(firstString(authors, "research"), year, record.PublicID)
		var builder strings.Builder
		fmt.Fprintf(&builder, "@%s{%s,\n", entryType, key)
		fmt.Fprintf(&builder, "  title = {%s},\n", bibTeXValue(record.Title))
		fmt.Fprintf(&builder, "  author = {%s},\n", bibTeXValue(strings.Join(authors, " and ")))
		if year > 0 {
			fmt.Fprintf(&builder, "  year = {%d},\n", year)
		}
		fmt.Fprintf(&builder, "  url = {%s}", bibTeXValue(record.URL))
		if doi != "" {
			fmt.Fprintf(&builder, ",\n  doi = {%s}", bibTeXValue(doi))
		}
		builder.WriteString("\n}\n")
		return []byte(builder.String()), "application/x-bibtex", "bib", nil
	case "ris":
		recordType := "JOUR"
		switch record.Type {
		case "book":
			recordType = "BOOK"
		case "thesis":
			recordType = "THES"
		case "report":
			recordType = "RPRT"
		case "dataset":
			recordType = "DATA"
		}
		lines := []string{"TY  - " + recordType, "TI  - " + risValue(record.Title)}
		for _, author := range authors {
			lines = append(lines, "AU  - "+risValue(author))
		}
		if year > 0 {
			lines = append(lines, "PY  - "+strconv.Itoa(year))
		}
		if record.Journal.Title != "" {
			lines = append(lines, "JO  - "+risValue(record.Journal.Title))
		}
		if doi != "" {
			lines = append(lines, "DO  - "+risValue(doi))
		}
		lines = append(lines, "UR  - "+risValue(record.URL), "ER  - ")
		return []byte(strings.Join(lines, "\r\n") + "\r\n"), "application/x-research-info-systems", "ris", nil
	case "json":
		type cslAuthor struct {
			Given   string `json:"given,omitempty"`
			Family  string `json:"family,omitempty"`
			Literal string `json:"literal,omitempty"`
		}
		type cslIssued struct {
			DateParts [][]int `json:"date-parts"`
		}
		type cslRecord struct {
			ID       string      `json:"id"`
			Type     string      `json:"type"`
			Title    string      `json:"title"`
			Abstract string      `json:"abstract,omitempty"`
			Author   []cslAuthor `json:"author,omitempty"`
			Issued   *cslIssued  `json:"issued,omitempty"`
			DOI      string      `json:"DOI,omitempty"`
			URL      string      `json:"URL"`
			Language string      `json:"language,omitempty"`
		}
		cslAuthors := make([]cslAuthor, 0, len(record.Contributors))
		for _, contributor := range record.Contributors {
			if contributor.Role != "author" {
				continue
			}
			cslAuthors = append(cslAuthors, cslAuthor{
				Given: contributor.GivenName, Family: contributor.FamilyName, Literal: contributor.DisplayName,
			})
		}
		var issued *cslIssued
		if year > 0 {
			issued = &cslIssued{DateParts: [][]int{{year}}}
		}
		body, err := json.MarshalIndent(cslRecord{
			ID: record.URL, Type: cslType(record.Type), Title: record.Title, Abstract: record.Abstract,
			Author: cslAuthors, Issued: issued, DOI: doi, URL: record.URL, Language: record.Language,
		}, "", "  ")
		if err != nil {
			return nil, "", "", err
		}
		return append(body, '\n'), "application/vnd.citationstyles.csl+json", "json", nil
	default:
		return nil, "", "", fmt.Errorf("unsupported citation format %q", format)
	}
}

func (handler *Handler) oai(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Content-Type", "text/xml; charset=utf-8")
	writer.Header().Set("X-Content-Type-Options", "nosniff")
	writer.Header().Set("Cache-Control", "public, max-age=60")

	query := request.URL.Query()
	verb := strings.TrimSpace(query.Get("verb"))
	responseDate := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	var content strings.Builder
	content.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	content.WriteString(`<OAI-PMH xmlns="http://www.openarchives.org/OAI/2.0/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:schemaLocation="http://www.openarchives.org/OAI/2.0/ http://www.openarchives.org/OAI/2.0/OAI-PMH.xsd">`)
	writeXMLTextElement(&content, "responseDate", responseDate)
	content.WriteString(`<request verb="` + xmlEscape(verb) + `">` + xmlEscape(handler.oaiBaseURL()) + `</request>`)

	allowed := map[string]bool{
		"Identify": true, "ListMetadataFormats": true, "ListSets": true,
		"ListIdentifiers": true, "ListRecords": true, "GetRecord": true,
	}
	if !allowed[verb] {
		writeOAIError(&content, "badVerb", "The verb is missing or invalid.")
		content.WriteString(`</OAI-PMH>`)
		_, _ = writer.Write([]byte(content.String()))
		return
	}

	var err error
	switch verb {
	case "Identify":
		err = handler.writeOAIIdentify(request, &content)
	case "ListMetadataFormats":
		content.WriteString(`<ListMetadataFormats><metadataFormat>`)
		writeXMLTextElement(&content, "metadataPrefix", "oai_dc")
		writeXMLTextElement(&content, "schema", "http://www.openarchives.org/OAI/2.0/oai_dc.xsd")
		writeXMLTextElement(&content, "metadataNamespace", "http://www.openarchives.org/OAI/2.0/oai_dc/")
		content.WriteString(`</metadataFormat></ListMetadataFormats>`)
	case "ListSets":
		content.WriteString(`<ListSets>`)
		for _, recordType := range researchTypes {
			content.WriteString(`<set>`)
			writeXMLTextElement(&content, "setSpec", recordType)
			writeXMLTextElement(&content, "setName", researchTypeLabels[recordType])
			content.WriteString(`</set>`)
		}
		content.WriteString(`</ListSets>`)
	default:
		err = handler.writeOAIRecords(request, &content, verb)
	}
	if err != nil {
		handler.logger.Error("serve Research OAI-PMH", "error", err, "verb", verb)
		writeOAIError(&content, "badArgument", "The repository could not process this request.")
	}
	content.WriteString(`</OAI-PMH>`)
	_, _ = writer.Write([]byte(content.String()))
}

func (handler *Handler) writeOAIIdentify(request *http.Request, content *strings.Builder) error {
	earliest, err := handler.interoperability.EarliestOAIDatestamp(request.Context())
	if err != nil {
		return err
	}
	content.WriteString(`<Identify>`)
	writeXMLTextElement(content, "repositoryName", handler.repositoryName)
	writeXMLTextElement(content, "baseURL", handler.oaiBaseURL())
	writeXMLTextElement(content, "protocolVersion", "2.0")
	writeXMLTextElement(content, "adminEmail", handler.adminEmail)
	writeXMLTextElement(content, "earliestDatestamp", earliest.UTC().Format("2006-01-02T15:04:05Z"))
	writeXMLTextElement(content, "deletedRecord", "persistent")
	writeXMLTextElement(content, "granularity", "YYYY-MM-DDThh:mm:ssZ")
	content.WriteString(`</Identify>`)
	return nil
}

func (handler *Handler) writeOAIRecords(request *http.Request, content *strings.Builder, verb string) error {
	query := request.URL.Query()
	metadataPrefix := strings.TrimSpace(query.Get("metadataPrefix"))
	if metadataPrefix != "oai_dc" {
		writeOAIError(content, "cannotDisseminateFormat", "Only oai_dc is supported.")
		return nil
	}

	requestQuery := OAIQuery{Locale: requestLocale(request), Limit: 100}
	if verb == "GetRecord" {
		identifier := strings.TrimSpace(query.Get("identifier"))
		if identifier == "" {
			writeOAIError(content, "badArgument", "identifier is required.")
			return nil
		}
		requestQuery.Identifier = oaiPublicID(identifier)
		var parsed pgtype.UUID
		if err := parsed.Scan(requestQuery.Identifier); err != nil || !parsed.Valid {
			writeOAIError(content, "idDoesNotExist", "The requested identifier does not exist.")
			return nil
		}
	} else {
		requestQuery.Type = strings.TrimSpace(query.Get("set"))
		if requestQuery.Type != "" && !containsString(researchTypes, requestQuery.Type) {
			writeOAIError(content, "noRecordsMatch", "No matching public record.")
			return nil
		}
		from, parseErr := parseOAIDate(query.Get("from"), false)
		if parseErr != nil {
			writeOAIError(content, "badArgument", "from must be YYYY-MM-DD or RFC3339.")
			return nil
		}
		until, parseErr := parseOAIDate(query.Get("until"), true)
		if parseErr != nil {
			writeOAIError(content, "badArgument", "until must be YYYY-MM-DD or RFC3339.")
			return nil
		}
		if from != nil && until != nil && from.After(*until) {
			writeOAIError(content, "badArgument", "from must not be later than until.")
			return nil
		}
		requestQuery.From, requestQuery.Until = from, until
	}

	records, err := handler.interoperability.ListOAI(request.Context(), requestQuery)
	if err != nil {
		return err
	}
	if len(records) == 0 {
		if verb == "GetRecord" {
			writeOAIError(content, "idDoesNotExist", "The requested identifier does not exist.")
		} else {
			writeOAIError(content, "noRecordsMatch", "No matching public record.")
		}
		return nil
	}

	content.WriteString("<" + verb + ">")
	for _, item := range records {
		if verb == "ListIdentifiers" {
			handler.writeOAIHeader(content, item)
			continue
		}
		content.WriteString(`<record>`)
		handler.writeOAIHeader(content, item)
		if item.Record.Status != "withdrawn" && item.Record.Status != "retracted" {
			content.WriteString(`<metadata>`)
			handler.writeOAIDublinCore(content, item.Record)
			content.WriteString(`</metadata>`)
		}
		content.WriteString(`</record>`)
	}
	content.WriteString("</" + verb + ">")
	return nil
}

func (handler *Handler) writeOAIHeader(content *strings.Builder, item OAIRecord) {
	content.WriteString(`<header`)
	if item.Record.Status == "withdrawn" || item.Record.Status == "retracted" {
		content.WriteString(` status="deleted"`)
	}
	content.WriteString(`>`)
	writeXMLTextElement(content, "identifier", handler.oaiIdentifier(item.Record.PublicID))
	writeXMLTextElement(content, "datestamp", item.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"))
	writeXMLTextElement(content, "setSpec", item.Record.Type)
	content.WriteString(`</header>`)
}

func (handler *Handler) writeOAIDublinCore(content *strings.Builder, record Record) {
	content.WriteString(`<oai_dc:dc xmlns:oai_dc="http://www.openarchives.org/OAI/2.0/oai_dc/" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:schemaLocation="http://www.openarchives.org/OAI/2.0/oai_dc/ http://www.openarchives.org/OAI/2.0/oai_dc.xsd">`)
	writeXMLTextElement(content, "dc:title", record.Title)
	writeXMLTextElement(content, "dc:description", record.Abstract)
	writeXMLTextElement(content, "dc:type", record.Type)
	writeXMLTextElement(content, "dc:language", record.Language)
	writeXMLTextElement(content, "dc:date", record.PublicationDate)
	writeXMLTextElement(content, "dc:identifier", record.URL)
	writeXMLTextElement(content, "dc:rights", record.License.Code)
	for _, contributor := range record.Contributors {
		if contributor.Role == "author" {
			writeXMLTextElement(content, "dc:creator", contributor.DisplayName)
		}
	}
	for _, subject := range record.Subjects {
		writeXMLTextElement(content, "dc:subject", subject.Title)
	}
	for _, keyword := range record.Keywords {
		writeXMLTextElement(content, "dc:subject", keyword)
	}
	for _, identifier := range record.Identifiers {
		writeXMLTextElement(content, "dc:identifier", strings.ToUpper(identifier.Scheme)+":"+identifier.Value)
	}
	content.WriteString(`</oai_dc:dc>`)
}

func (handler *Handler) oaiBaseURL() string {
	return strings.TrimRight(handler.publicWebURL, "/") + "/oai/research"
}

func (handler *Handler) oaiIdentifier(publicID string) string {
	host := "localhost"
	if parsed, err := url.Parse(handler.publicWebURL); err == nil && parsed.Hostname() != "" {
		host = parsed.Hostname()
	}
	return "oai:" + host + ":research/" + publicID
}

func citationAuthors(record Record) []string {
	authors := make([]string, 0, len(record.Contributors))
	for _, contributor := range record.Contributors {
		if contributor.Role == "author" && strings.TrimSpace(contributor.DisplayName) != "" {
			authors = append(authors, strings.TrimSpace(contributor.DisplayName))
		}
	}
	return authors
}

func citationDOI(record Record) string {
	for _, identifier := range record.Identifiers {
		if strings.EqualFold(identifier.Scheme, "doi") {
			return strings.TrimSpace(identifier.Value)
		}
	}
	return ""
}

func citationYear(record Record) int {
	if len(record.PublicationDate) >= 4 {
		if year, err := strconv.Atoi(record.PublicationDate[:4]); err == nil {
			return year
		}
	}
	if record.PublishedAt != nil {
		return record.PublishedAt.UTC().Year()
	}
	return 0
}

func cslType(recordType string) string {
	switch recordType {
	case "book":
		return "book"
	case "book_chapter":
		return "chapter"
	case "thesis":
		return "thesis"
	case "conference_paper":
		return "paper-conference"
	case "report":
		return "report"
	case "dataset":
		return "dataset"
	default:
		return "article-journal"
	}
}

func safeCitationFilename(slug string, extension string) string {
	value := strings.Map(func(character rune) rune {
		if unicode.IsLetter(character) || unicode.IsDigit(character) || character == '-' || character == '_' {
			return character
		}
		return '-'
	}, strings.TrimSpace(slug))
	value = strings.Trim(strings.Join(strings.FieldsFunc(value, func(character rune) bool { return character == '-' }), "-"), "-")
	if value == "" {
		value = "research-citation"
	}
	return value + "." + extension
}

func citationKey(author string, year int, publicID string) string {
	value := strings.ToLower(author + strconv.Itoa(year) + publicID)
	value = strings.Map(func(character rune) rune {
		if unicode.IsLetter(character) || unicode.IsDigit(character) {
			return character
		}
		return -1
	}, value)
	if value == "" {
		return "research"
	}
	return value
}

func bibTeXValue(value string) string {
	value = strings.Join(strings.Fields(value), " ")
	return strings.NewReplacer(`\`, `\\`, `{`, `\{`, `}`, `\}`).Replace(value)
}

func risValue(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func firstString(values []string, fallback string) string {
	if len(values) > 0 && values[0] != "" {
		return values[0]
	}
	return fallback
}

func parseOAIDate(value string, endOfDay bool) (*time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	if parsed, err := time.Parse("2006-01-02", value); err == nil {
		parsed = parsed.UTC()
		if endOfDay {
			parsed = parsed.Add(24*time.Hour - time.Nanosecond)
		}
		return &parsed, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, err
	}
	parsed = parsed.UTC()
	return &parsed, nil
}

func oaiPublicID(identifier string) string {
	identifier = strings.TrimSpace(identifier)
	if index := strings.LastIndex(identifier, "/"); index >= 0 {
		return identifier[index+1:]
	}
	return identifier
}

func containsString(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}

func writeXMLTextElement(content *strings.Builder, name string, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	content.WriteString("<" + name + ">" + xmlEscape(value) + "</" + name + ">")
}

func writeOAIError(content *strings.Builder, code string, message string) {
	content.WriteString(`<error code="` + xmlEscape(code) + `">` + xmlEscape(message) + `</error>`)
}

func xmlEscape(value string) string {
	var buffer bytes.Buffer
	_ = xml.EscapeText(&buffer, []byte(value))
	return buffer.String()
}
