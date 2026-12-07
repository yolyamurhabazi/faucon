package main

import (
	"bufio"
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const policyVersion = "2026-09-23.1"

type manifest struct {
	SchemaVersion             int                  `json:"schema_version"`
	Source                    string               `json:"source"`
	Database                  string               `json:"database"`
	GeneratedAt               time.Time            `json:"generated_at"`
	SourceSnapshotGeneratedAt *time.Time           `json:"source_snapshot_generated_at,omitempty"`
	CatalogSHA256             string               `json:"catalog_sha256"`
	BatchSize                 int                  `json:"batch_size"`
	DomainFilter              *string              `json:"domain_filter"`
	SourcePosition            json.RawMessage      `json:"source_position,omitempty"`
	TableCount                int                  `json:"table_count"`
	RowCount                  int64                `json:"row_count"`
	Tables                    []manifestTable      `json:"tables"`
	Anonymization             *anonymizationReport `json:"anonymization,omitempty"`
}

type manifestTable struct {
	Table        string          `json:"table"`
	Domain       string          `json:"domain"`
	Disposition  string          `json:"disposition"`
	TargetSchema string          `json:"target_schema"`
	KeyStrategy  string          `json:"key_strategy"`
	Rows         int64           `json:"rows"`
	OrderBy      []string        `json:"order_by"`
	Batches      []manifestBatch `json:"batches"`
}

type manifestBatch struct {
	File   string `json:"file"`
	Rows   int    `json:"rows"`
	SHA256 string `json:"sha256"`
}

type anonymizationReport struct {
	PolicyVersion   string `json:"policy_version"`
	KeyFingerprint  string `json:"key_fingerprint"`
	SanitizedRows   int64  `json:"sanitized_rows"`
	SanitizedFields int64  `json:"sanitized_fields"`
}

type catalog struct {
	Tables []catalogTable `json:"tables"`
}

type catalogTable struct {
	Table string   `json:"table"`
	Risks []string `json:"risks"`
}

type tablePolicy struct {
	Personal       bool
	Authentication bool
	Financial      bool
}

type sanitizer struct {
	key []byte
}

func main() {
	input := flag.String("input", "", "verified MySQL v2 batch export directory")
	output := flag.String("output", "", "new sanitized batch export directory")
	catalogPath := flag.String("catalog", "", "path to data-catalog.mysql.json")
	workspaceRoot := flag.String("workspace-root", "", "workspace root that must never contain sanitized or raw exports")
	confirm := flag.String("confirm", "", "must equal ANONYMIZE_NON_PRODUCTION")
	flag.Parse()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	if *confirm != "ANONYMIZE_NON_PRODUCTION" {
		logger.Error("explicit non-production confirmation is required")
		os.Exit(2)
	}
	key := []byte(os.Getenv("LMS_ANONYMIZATION_KEY"))
	if len(key) < 32 {
		logger.Error("LMS_ANONYMIZATION_KEY must contain at least 32 bytes")
		os.Exit(2)
	}
	paths, err := validatePaths(*input, *output, *catalogPath, *workspaceRoot)
	if err != nil {
		logger.Error("validate sanitizer paths", "error", err)
		os.Exit(1)
	}
	policies, err := readPolicies(paths.catalog)
	if err != nil {
		logger.Error("read anonymization policies", "error", err)
		os.Exit(1)
	}
	source, err := readManifest(paths.input)
	if err != nil {
		logger.Error("read source manifest", "error", err)
		os.Exit(1)
	}
	if source.SchemaVersion != 2 || source.Source != "laravel-mysql" || len(source.SourcePosition) == 0 {
		logger.Error("only a verified raw schema-v2 snapshot can be sanitized")
		os.Exit(1)
	}

	if err := os.Mkdir(paths.output, 0o700); err != nil {
		logger.Error("create sanitized output directory", "error", err)
		os.Exit(1)
	}
	complete := false
	defer func() {
		if !complete {
			_ = os.RemoveAll(paths.output)
		}
	}()

	processor := sanitizer{key: key}
	var sanitizedRows, sanitizedFields int64
	for tableIndex := range source.Tables {
		table := &source.Tables[tableIndex]
		policy := policies[table.Table]
		for batchIndex := range table.Batches {
			batch := &table.Batches[batchIndex]
			rows, fields, checksum, err := processor.processBatch(paths.input, paths.output, *table, *batch, policy)
			if err != nil {
				logger.Error("sanitize batch", "table", table.Table, "batch", batch.File, "error", err)
				os.Exit(1)
			}
			if rows != batch.Rows {
				logger.Error("sanitized row count mismatch", "table", table.Table, "expected", batch.Rows, "actual", rows)
				os.Exit(1)
			}
			batch.SHA256 = checksum
			if fields > 0 {
				sanitizedRows += int64(rows)
				sanitizedFields += fields
			}
		}
	}

	sourceGeneratedAt := source.GeneratedAt
	keyFingerprint := sha256.Sum256(key)
	source.SchemaVersion = 3
	source.Source = "laravel-mysql-sanitized"
	source.SourceSnapshotGeneratedAt = &sourceGeneratedAt
	source.GeneratedAt = time.Now().UTC()
	source.SourcePosition = nil
	source.Anonymization = &anonymizationReport{
		PolicyVersion: policyVersion, KeyFingerprint: hex.EncodeToString(keyFingerprint[:8]),
		SanitizedRows: sanitizedRows, SanitizedFields: sanitizedFields,
	}
	manifestBytes, err := json.MarshalIndent(source, "", "  ")
	if err != nil {
		logger.Error("encode sanitized manifest", "error", err)
		os.Exit(1)
	}
	manifestBytes = append(manifestBytes, '\n')
	if err := os.WriteFile(filepath.Join(paths.output, "manifest.json"), manifestBytes, 0o600); err != nil {
		logger.Error("write sanitized manifest", "error", err)
		os.Exit(1)
	}
	manifestHash := sha256.Sum256(manifestBytes)
	if err := os.WriteFile(filepath.Join(paths.output, "manifest.json.sha256"),
		[]byte(hex.EncodeToString(manifestHash[:])+"  manifest.json\n"), 0o600); err != nil {
		logger.Error("write manifest checksum", "error", err)
		os.Exit(1)
	}
	complete = true
	logger.Info("non-production snapshot sanitized",
		"tables", source.TableCount,
		"rows", source.RowCount,
		"sanitized_rows", sanitizedRows,
		"sanitized_fields", sanitizedFields,
		"manifest_sha256", hex.EncodeToString(manifestHash[:]),
	)
}

type validatedPaths struct {
	input, output, catalog string
}

func validatePaths(input, output, catalogPath, workspaceRoot string) (validatedPaths, error) {
	if strings.TrimSpace(input) == "" || strings.TrimSpace(output) == "" || strings.TrimSpace(catalogPath) == "" || strings.TrimSpace(workspaceRoot) == "" {
		return validatedPaths{}, errors.New("input, output, catalog and workspace-root are required")
	}
	inputPath, err := filepath.Abs(input)
	if err != nil {
		return validatedPaths{}, err
	}
	outputPath, err := filepath.Abs(output)
	if err != nil {
		return validatedPaths{}, err
	}
	catalog, err := filepath.Abs(catalogPath)
	if err != nil {
		return validatedPaths{}, err
	}
	workspace, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return validatedPaths{}, err
	}
	if inputPath == outputPath || pathContains(inputPath, outputPath) || pathContains(outputPath, inputPath) {
		return validatedPaths{}, errors.New("input and output directories must be separate and non-nested")
	}
	if pathContains(workspace, inputPath) || pathContains(workspace, outputPath) {
		return validatedPaths{}, errors.New("snapshot directories must stay outside the Web workspace")
	}
	if _, err := os.Stat(filepath.Join(inputPath, "manifest.json")); err != nil {
		return validatedPaths{}, fmt.Errorf("source manifest: %w", err)
	}
	if _, err := os.Stat(catalog); err != nil {
		return validatedPaths{}, fmt.Errorf("catalog: %w", err)
	}
	if _, err := os.Stat(outputPath); err == nil {
		return validatedPaths{}, errors.New("output directory already exists")
	} else if !errors.Is(err, os.ErrNotExist) {
		return validatedPaths{}, err
	}
	return validatedPaths{input: inputPath, output: outputPath, catalog: catalog}, nil
}

func pathContains(parent, child string) bool {
	relative, err := filepath.Rel(parent, child)
	return err == nil && relative != "." && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func readManifest(root string) (manifest, error) {
	contents, err := os.ReadFile(filepath.Join(root, "manifest.json"))
	if err != nil {
		return manifest{}, err
	}
	var value manifest
	if err := json.Unmarshal(contents, &value); err != nil {
		return manifest{}, err
	}
	return value, nil
}

func readPolicies(path string) (map[string]tablePolicy, error) {
	contents, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var source catalog
	if err := json.Unmarshal(contents, &source); err != nil {
		return nil, err
	}
	policies := make(map[string]tablePolicy, len(source.Tables))
	for _, table := range source.Tables {
		policy := tablePolicy{}
		for _, risk := range table.Risks {
			switch risk {
			case "personal_data":
				policy.Personal = true
			case "authentication_secret":
				policy.Authentication = true
			case "financial":
				policy.Financial = true
			}
		}
		policies[table.Table] = policy
	}
	return policies, nil
}

func (s sanitizer) processBatch(inputRoot, outputRoot string, table manifestTable, batch manifestBatch, policy tablePolicy) (int, int64, string, error) {
	inputPath := filepath.Join(inputRoot, filepath.FromSlash(batch.File))
	outputPath := filepath.Join(outputRoot, filepath.FromSlash(batch.File))
	if !pathContains(inputRoot, inputPath) || !pathContains(outputRoot, outputPath) {
		return 0, 0, "", errors.New("batch path escapes its snapshot root")
	}
	input, err := os.Open(inputPath)
	if err != nil {
		return 0, 0, "", err
	}
	defer input.Close()
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o700); err != nil {
		return 0, 0, "", err
	}
	output, err := os.OpenFile(outputPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, 0, "", err
	}
	success := false
	defer func() {
		_ = output.Close()
		if !success {
			_ = os.Remove(outputPath)
		}
	}()
	hash := sha256.New()
	writer := io.MultiWriter(output, hash)
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 64*1024), 32*1024*1024)
	rows := 0
	var changedFields int64
	for scanner.Scan() {
		decoder := json.NewDecoder(bytes.NewReader(scanner.Bytes()))
		decoder.UseNumber()
		var row map[string]any
		if err := decoder.Decode(&row); err != nil {
			return rows, changedFields, "", fmt.Errorf("decode row %d: %w", rows+1, err)
		}
		changedFields += int64(s.sanitizeRow(table.Table, row, policy))
		encoded, err := json.Marshal(row)
		if err != nil {
			return rows, changedFields, "", err
		}
		if _, err := writer.Write(append(encoded, '\n')); err != nil {
			return rows, changedFields, "", err
		}
		rows++
	}
	if err := scanner.Err(); err != nil {
		return rows, changedFields, "", err
	}
	if err := output.Sync(); err != nil {
		return rows, changedFields, "", err
	}
	if err := output.Close(); err != nil {
		return rows, changedFields, "", err
	}
	success = true
	return rows, changedFields, hex.EncodeToString(hash.Sum(nil)), nil
}

func (s sanitizer) sanitizeRow(table string, row map[string]any, policy tablePolicy) int {
	changed := 0
	for column, value := range row {
		if value == nil || value == "" {
			continue
		}
		kind := classifyColumn(table, column, policy)
		if kind == "" {
			continue
		}
		digest := s.digest(table + ":" + column + ":" + fmt.Sprint(value))
		var replacement any
		switch kind {
		case "secret", "file":
			replacement = nil
		case "email":
			replacement = "u-" + digest[:20] + "@example.invalid"
		case "phone":
			replacement = "+999" + decimalDigits(digest, 12)
		case "username":
			replacement = "user_" + digest[:16]
		case "name":
			replacement = "User " + strings.ToUpper(digest[:10])
		case "ip":
			replacement = "192.0.2." + fmt.Sprint(1+hexByte(digest[:2])%254)
		case "url":
			replacement = "https://example.invalid/" + digest[:20]
		case "identifier":
			replacement = "anon-" + digest[:24]
		default:
			replacement = "[redacted:" + digest[:16] + "]"
		}
		if fmt.Sprint(replacement) != fmt.Sprint(value) {
			row[column] = replacement
			changed++
		}
	}
	return changed
}

var explicitSensitiveColumns = map[string]map[string]string{
	"comments_reports":                    {"message": "text"},
	"contacts":                            {"subject": "text", "message": "text", "reply": "text"},
	"course_chat_messages":                {"message": "text", "file_path": "file", "file_name": "file"},
	"event_reports":                       {"message": "text"},
	"forum_topic_reports":                 {"message": "text"},
	"job_reports":                         {"message": "text"},
	"professional_audit_logs":             {"before": "text", "after": "text", "ip_hash": "identifier"},
	"professional_conversations":          {"title": "text"},
	"professional_messages":               {"body": "text", "metadata": "text"},
	"professional_profiles":               {"summary": "text", "location": "text"},
	"professional_reports":                {"details": "text", "resolution": "text"},
	"public_chat_messages":                {"message": "text"},
	"research_contributors":               {"given_name": "name", "family_name": "name", "display_name": "name", "orcid": "identifier"},
	"reserve_meetings":                    {"link": "url", "description": "text"},
	"support_conversations":               {"attach": "file", "message": "text"},
	"upcoming_course_reports":             {"message": "text"},
	"user_profile_attachments":            {"attachment": "file"},
	"verifications":                       {"code": "secret"},
	"webinar_assignment_history_messages": {"message": "text", "file_title": "file", "file_path": "file"},
	"webinar_reports":                     {"message": "text"},
}

func classifyColumn(table, column string, policy tablePolicy) string {
	name := strings.ToLower(column)
	if columns := explicitSensitiveColumns[strings.ToLower(table)]; columns != nil {
		if kind := columns[name]; kind != "" {
			return kind
		}
	}
	if policy.Authentication {
		if name == "password" || strings.Contains(name, "token") || strings.Contains(name, "secret") ||
			name == "api_key" || name == "jwt" || name == "code" {
			return "secret"
		}
	}
	if policy.Personal {
		switch {
		case strings.Contains(name, "email"):
			return "email"
		case strings.Contains(name, "phone") || strings.Contains(name, "mobile"):
			return "phone"
		case name == "username":
			return "username"
		case name == "name" || name == "full_name":
			return "name"
		case name == "ip":
			return "ip"
		case name == "url" || name == "link":
			return "url"
		case name == "google_id" || name == "github_id" || name == "facebook_id" || name == "session_id":
			return "identifier"
		case name == "avatar" || name == "cover_img" || name == "profile_video" ||
			name == "profile_secondary_image" || name == "identity_scan" || name == "certificate":
			return "file"
		case name == "address" || name == "location" || name == "geo_center" || name == "zip_code" ||
			name == "city" || name == "subject" || name == "message" || name == "reply" ||
			name == "description" || name == "bio" || name == "about" || name == "headline" ||
			name == "offline_message":
			return "text"
		}
	}
	if policy.Financial {
		switch name {
		case "account", "account_number", "iban", "swift", "card", "card_number", "routing_number",
			"tax_id", "holder", "holder_name", "payment_reference", "provider_reference", "authority":
			return "identifier"
		}
	}
	return ""
}

func (s sanitizer) digest(value string) string {
	mac := hmac.New(sha256.New, s.key)
	_, _ = mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil))
}

func decimalDigits(hexDigest string, length int) string {
	var value strings.Builder
	for index := 0; value.Len() < length && index+2 <= len(hexDigest); index += 2 {
		value.WriteByte(byte('0' + hexByte(hexDigest[index:index+2])%10))
	}
	return value.String()
}

func hexByte(value string) int {
	decoded, err := hex.DecodeString(value)
	if err != nil || len(decoded) == 0 {
		return 0
	}
	return int(decoded[0])
}
