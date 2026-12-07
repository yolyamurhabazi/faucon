package avatars

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"html"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var (
	identifierPattern = regexp.MustCompile(`^(?:generated|[1-9][0-9]{0,18}|[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})$`)
	hexPattern        = regexp.MustCompile(`^[0-9a-fA-F]{6}$`)
)

var backgrounds = []string{"5e35b1", "3949ab", "1e88e5", "00897b", "43a047", "f57c00", "d84315", "6d4c41", "546e7a", "c62828", "8e24aa", "00838f"}

type Handler struct {
	repository Repository
	logger     *slog.Logger
}

func NewHandler(repository Repository, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, logger: logger}
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v3/avatars/{identifier}", handler.show)
}

func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !identifierPattern.MatchString(identifier) {
		http.NotFound(writer, request)
		return
	}
	query := request.URL.Query()
	name := strings.TrimSpace(query.Get("name"))
	background, color := "", ""
	if identifier != "generated" {
		style, err := handler.repository.FindStyle(request.Context(), identifier)
		if err != nil && !errors.Is(err, ErrNotFound) {
			handler.logger.Error("query avatar style", "error", err)
			http.Error(writer, "Avatar service unavailable.", http.StatusInternalServerError)
			return
		}
		if err == nil {
			if name == "" {
				name = style.DisplayName
			}
			background, color = safeHex(style.Background), safeHex(style.Color)
		}
	}
	if name == "" {
		name = "LMS"
	}
	if custom := safeHex(query.Get("background")); custom != "" {
		background = custom
	}
	if custom := safeHex(query.Get("color")); custom != "" {
		color = custom
	}
	if background == "" {
		digest := sha256.Sum256([]byte(identifier + "\x00" + strings.ToLower(name)))
		background = backgrounds[int(digest[0])%len(backgrounds)]
	}
	if color == "" {
		color = "ffffff"
	}

	size := boundedInteger(query.Get("size"), 64, 24, 512)
	length := boundedInteger(query.Get("length"), 2, 1, 3)
	fontRatio := boundedFloat(query.Get("fontSize"), .5, .2, .8)
	uppercase := booleanValue(query.Get("uppercase"), true)
	rounded := booleanValue(query.Get("rounded"), true)
	initials := makeInitials(name, length, uppercase)
	fontSize := int(float64(size)*fontRatio + .5)
	radius := "0"
	if rounded {
		radius = "50%"
	}
	label := html.EscapeString(initials)
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="` + strconv.Itoa(size) + `" height="` + strconv.Itoa(size) + `" viewBox="0 0 ` + strconv.Itoa(size) + ` ` + strconv.Itoa(size) + `" role="img" aria-label="` + label + `"><rect width="` + strconv.Itoa(size) + `" height="` + strconv.Itoa(size) + `" rx="` + radius + `" fill="#` + background + `"/><text x="50%" y="50%" dominant-baseline="central" text-anchor="middle" fill="#` + color + `" font-family="Arial, sans-serif" font-size="` + strconv.Itoa(fontSize) + `" font-weight="700">` + label + `</text></svg>`
	digest := sha256.Sum256([]byte(svg))

	writer.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	writer.Header().Set("Cache-Control", "public, max-age=86400, immutable")
	writer.Header().Set("ETag", `"`+hex.EncodeToString(digest[:])+`"`)
	writer.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write([]byte(svg))
}

func makeInitials(name string, length int, uppercase bool) string {
	words := strings.Fields(name)
	result := make([]rune, 0, length)
	for _, word := range words {
		for _, character := range word {
			result = append(result, character)
			break
		}
		if len(result) == length {
			break
		}
	}
	if len(result) == 0 {
		return "?"
	}
	value := string(result)
	if uppercase {
		value = strings.Map(unicode.ToUpper, value)
	}
	return value
}

func safeHex(value string) string {
	value = strings.TrimPrefix(strings.TrimSpace(value), "#")
	if !hexPattern.MatchString(value) {
		return ""
	}
	return strings.ToLower(value)
}

func boundedInteger(value string, fallback, minimum, maximum int) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return fallback
	}
	if parsed < minimum {
		return minimum
	}
	if parsed > maximum {
		return maximum
	}
	return parsed
}

func boundedFloat(value string, fallback, minimum, maximum float64) float64 {
	parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return fallback
	}
	if parsed < minimum {
		return minimum
	}
	if parsed > maximum {
		return maximum
	}
	return parsed
}

func booleanValue(value string, fallback bool) bool {
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}
