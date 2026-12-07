package research

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"mime"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"lms.local/platform/internal/identity"
)

func (handler *Handler) serveFile(writer http.ResponseWriter, request *http.Request) {
	recordID := strings.TrimSpace(request.PathValue("publicID"))
	fileID := strings.TrimSpace(request.PathValue("fileID"))
	disposition := strings.TrimSpace(request.PathValue("disposition"))
	if !validResearchUUID(recordID) || !validResearchUUID(fileID) || (disposition != "view" && disposition != "download") {
		http.NotFound(writer, request)
		return
	}

	principal, authenticated := identity.PrincipalFromContext(request.Context())
	viewerID := ""
	if authenticated {
		viewerID = principal.ID
	}
	delivery, err := handler.fileDelivery.FindFileDelivery(request.Context(), recordID, fileID, viewerID)
	if errors.Is(err, ErrFileNotFound) {
		http.NotFound(writer, request)
		return
	}
	if err != nil {
		handler.internalError(writer, request, "authorize Research file", err)
		return
	}
	if !handler.canDeliverFile(delivery, principal, authenticated, time.Now().UTC()) {
		http.NotFound(writer, request)
		return
	}

	file, err := handler.files.Open(request.Context(), delivery)
	if errors.Is(err, ErrFileUnavailable) {
		http.NotFound(writer, request)
		return
	}
	if err != nil {
		handler.internalError(writer, request, "open Research file", err)
		return
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Size() != delivery.SizeBytes {
		http.NotFound(writer, request)
		return
	}

	eventType := "file_view"
	if disposition == "download" {
		eventType = "download"
	}
	metadata, _ := json.Marshal(map[string]string{"referrer_host": referrerHost(request.Referer())})
	if _, err := handler.fileDelivery.RecordFileMetric(request.Context(), FileMetric{
		RecordID: delivery.RecordID, FileID: delivery.PublicID, AccountID: viewerID,
		EventType: eventType, VisitorHash: handler.fileVisitorHash(request), Metadata: metadata, OccurredAt: time.Now().UTC(),
	}); err != nil {
		handler.logger.Warn("record Research file metric", "error", err, "file_id", delivery.PublicID, "event_type", eventType)
	}

	contentType := safeResearchContentType(delivery.MIMEType)
	contentDisposition := "attachment"
	if disposition == "view" && safeInlineResearchContent(contentType) {
		contentDisposition = "inline"
	}
	name := safeResearchDownloadName(delivery.Name)
	writer.Header().Set("Content-Type", contentType)
	writer.Header().Set("Content-Disposition", mime.FormatMediaType(contentDisposition, map[string]string{"filename": name}))
	writer.Header().Set("Content-Length", strconv.FormatInt(stat.Size(), 10))
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.Header().Set("X-Content-Type-Options", "nosniff")
	writer.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
	http.ServeContent(writer, request, name, stat.ModTime(), file)
}

func (handler *Handler) canDeliverFile(delivery FileDelivery, principal identity.Principal, authenticated bool, now time.Time) bool {
	if delivery.ScanStatus != "clean" && (delivery.ScanStatus != "not_configured" || handler.requireAntivirus) {
		return false
	}
	isAdministrator := false
	if authenticated {
		for _, role := range principal.Roles {
			if role == "admin" {
				isAdministrator = true
				break
			}
		}
	}
	if authenticated && (principal.ID == delivery.RecordOwnerID || isAdministrator) {
		return true
	}
	if delivery.Blocked || (delivery.RecordStatus != "published" && delivery.RecordStatus != "withdrawn") {
		return false
	}

	access := delivery.AccessLevel
	embargoUntil := delivery.EmbargoUntil
	if access == "inherit" {
		access = delivery.RecordAccessLevel
		if embargoUntil == nil {
			embargoUntil = delivery.RecordEmbargoUntil
		}
	}
	switch access {
	case "public":
		return true
	case "authenticated":
		return authenticated && principal.Verified
	case "embargo":
		return embargoUntil != nil && !embargoUntil.After(now)
	default:
		return false
	}
}

func (handler *Handler) fileVisitorHash(request *http.Request) string {
	host, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil {
		host = request.RemoteAddr
	}
	key := handler.metricKey
	if len(key) == 0 {
		key = []byte("local-research-metric-key")
	}
	digest := hmac.New(sha256.New, key)
	_, _ = digest.Write([]byte(host + "|" + strings.TrimSpace(request.UserAgent())))
	return hex.EncodeToString(digest.Sum(nil))
}

func validResearchUUID(value string) bool {
	var identifier pgtype.UUID
	return identifier.Scan(value) == nil && identifier.Valid
}

func safeResearchDownloadName(value string) string {
	value = filepath.Base(strings.TrimSpace(strings.ReplaceAll(value, "\\", "/")))
	value = strings.Map(func(character rune) rune {
		if character == '\r' || character == '\n' || character == 0 {
			return -1
		}
		return character
	}, value)
	if value == "" || value == "." {
		return "research-file"
	}
	return value
}

func safeResearchContentType(value string) string {
	mediaType, _, err := mime.ParseMediaType(strings.TrimSpace(value))
	if err != nil || mediaType == "" {
		return "application/octet-stream"
	}
	return strings.ToLower(mediaType)
}

func safeInlineResearchContent(contentType string) bool {
	switch contentType {
	case "application/pdf", "image/jpeg", "image/png", "image/webp", "text/plain":
		return true
	default:
		return false
	}
}

func referrerHost(value string) string {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}
