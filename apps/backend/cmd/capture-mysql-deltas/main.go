package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	gomysql "github.com/go-mysql-org/go-mysql/mysql"
	"github.com/go-mysql-org/go-mysql/replication"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	platformcdc "lms.local/platform/internal/platform/cdc"
	"lms.local/platform/internal/platform/config"
)

type sourceConfig struct {
	SchemaVersion int    `json:"schema_version"`
	Host          string `json:"host"`
	Port          uint16 `json:"port"`
	Database      string `json:"database"`
	Username      string `json:"username"`
	Password      string `json:"password"`
	ServerID      uint32 `json:"server_id"`
}

type dataCatalog struct {
	Tables []catalogTable `json:"tables"`
}

type catalogTable struct {
	Table       string          `json:"table"`
	Disposition string          `json:"disposition"`
	Columns     []catalogColumn `json:"columns"`
	Indexes     []catalogIndex  `json:"indexes"`
}

type catalogColumn struct {
	Name       string `json:"name"`
	DataType   string `json:"data_type"`
	ColumnType string `json:"column_type"`
}

type catalogIndex struct {
	Name    string   `json:"name"`
	Unique  bool     `json:"unique"`
	Columns []string `json:"columns"`
}

type tableDefinition struct {
	Columns    []catalogColumn
	KeyColumns []string
}

type snapshotPosition struct {
	Type     string `json:"type"`
	File     string `json:"file"`
	Position uint32 `json:"position"`
}

type runMetadata struct {
	SourcePosition *snapshotPosition `json:"source_position"`
}

type checkpoint struct {
	File     string
	Position uint32
}

type deltaChange struct {
	SourcePosition string
	TableName      string
	Operation      string
	SourceKey      map[string]any
	Payload        map[string]any
	EventSHA256    string
	CapturedAt     time.Time
	EventIndex     int
	SourceServerID uint32
	SourceFile     string
	SourceLogPos   uint32
}

type capturer struct {
	runID           string
	streamName      string
	database        string
	definitions     map[string]tableDefinition
	pool            *pgxpool.Pool
	logger          *slog.Logger
	currentFile     string
	pending         []deltaChange
	transactions    int
	maxTransactions int
	heartbeats      *platformcdc.HeartbeatStore
	heartbeatName   string
}

func main() {
	runID := flag.String("run", "", "reconciled migration run UUID; defaults to latest")
	sourcePath := flag.String("source-config", "", "path to the private MySQL CDC configuration")
	catalogPath := flag.String("catalog", "", "path to data-catalog.mysql.json")
	tlsCAPath := flag.String("tls-ca", "", "optional PEM CA used to authenticate and encrypt the MySQL connection")
	streamName := flag.String("stream", "mysql-primary", "stable stream name")
	idleTimeout := flag.Duration("idle-timeout", 0, "exit successfully after this period without an event; zero waits forever")
	maxTransactions := flag.Int("max-transactions", 0, "exit after capturing this many transaction boundaries; zero is unlimited")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if strings.TrimSpace(*sourcePath) == "" || strings.TrimSpace(*catalogPath) == "" {
		logger.Error("source configuration and catalog are required")
		os.Exit(2)
	}
	source, err := readSourceConfig(*sourcePath)
	if err != nil {
		logger.Error("read MySQL CDC configuration", "error", err)
		os.Exit(1)
	}
	definitions, err := readCatalog(*catalogPath)
	if err != nil {
		logger.Error("read data catalog", "error", err)
		os.Exit(1)
	}
	tlsConfig, err := buildTLSConfig(strings.TrimSpace(*tlsCAPath))
	if err != nil {
		logger.Error("configure MySQL TLS", "error", err)
		os.Exit(1)
	}

	cfg := config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := pgxpool.New(ctx, cfg.PostgresURL)
	if err != nil {
		logger.Error("open PostgreSQL pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	selectedRun, start, err := initializeCheckpoint(ctx, pool, strings.TrimSpace(*runID), *streamName)
	if err != nil {
		logger.Error("initialize delta checkpoint", "error", err)
		os.Exit(1)
	}
	heartbeats := platformcdc.NewHeartbeatStore(pool)
	heartbeatName := platformcdc.WorkerName("capture")
	if err := heartbeats.Start(ctx, heartbeatName, "capture", selectedRun, map[string]any{
		"stream": *streamName, "source_file": start.File, "source_position": start.Position,
	}); err != nil {
		logger.Error("start CDC capture heartbeat", "error", err)
		os.Exit(1)
	}
	pulseContext, stopPulse := context.WithCancel(ctx)
	go heartbeats.Pulse(pulseContext, heartbeatName, 10*time.Second, map[string]any{"stream": *streamName})

	cdcLogger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelWarn}))
	syncer := replication.NewBinlogSyncer(replication.BinlogSyncerConfig{
		ServerID:                source.ServerID,
		Flavor:                  "mysql",
		Host:                    source.Host,
		Port:                    source.Port,
		User:                    source.Username,
		Password:                source.Password,
		TLSConfig:               tlsConfig,
		Charset:                 "utf8mb4",
		TimestampStringLocation: time.UTC,
		HeartbeatPeriod:         10 * time.Second,
		ReadTimeout:             60 * time.Second,
		MaxReconnectAttempts:    0,
		VerifyChecksum:          true,
		Logger:                  cdcLogger,
	})
	defer syncer.Close()
	streamer, err := syncer.StartSync(gomysql.Position{Name: start.File, Pos: start.Position})
	if err != nil {
		stopPulse()
		finishContext, finishCancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = heartbeats.Finish(finishContext, heartbeatName, "failed", map[string]any{"reason": "source_connection_failed"})
		finishCancel()
		logger.Error("start MySQL binlog stream", "run_id", selectedRun, "error", err)
		os.Exit(1)
	}

	worker := &capturer{
		runID: selectedRun, streamName: *streamName, database: source.Database,
		definitions: definitions, pool: pool, logger: logger, currentFile: start.File,
		maxTransactions: max(0, *maxTransactions),
		heartbeats:      heartbeats, heartbeatName: heartbeatName,
	}
	logger.Info("MySQL delta capture started",
		"run_id", selectedRun,
		"stream", *streamName,
		"source_file", start.File,
		"source_position", start.Position,
		"tables", len(definitions),
	)
	if err := worker.capture(ctx, streamer, *idleTimeout); err != nil {
		stopPulse()
		finishContext, finishCancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = heartbeats.Finish(finishContext, heartbeatName, "failed", map[string]any{"reason": "capture_failed"})
		finishCancel()
		logger.Error("capture MySQL deltas", "run_id", selectedRun, "error", err)
		os.Exit(1)
	}
	stopPulse()
	finishContext, finishCancel := context.WithTimeout(context.Background(), 5*time.Second)
	_ = heartbeats.Beat(finishContext, heartbeatName, true, map[string]any{"transactions": worker.transactions, "pending_events": len(worker.pending)})
	_ = heartbeats.Finish(finishContext, heartbeatName, "stopped", map[string]any{"reason": "clean_shutdown"})
	finishCancel()
	logger.Info("MySQL delta capture stopped cleanly",
		"run_id", selectedRun,
		"transactions", worker.transactions,
		"pending_uncommitted_events", len(worker.pending),
	)
}

func buildTLSConfig(caPath string) (*tls.Config, error) {
	if caPath == "" {
		return nil, nil
	}
	pem, err := os.ReadFile(caPath)
	if err != nil {
		return nil, fmt.Errorf("read MySQL CA: %w", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return nil, errors.New("MySQL CA file contains no valid certificate")
	}
	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		// MySQL's generated local certificate has no SAN. The standard hostname
		// verifier therefore cannot validate it, so the callback below performs
		// a strict chain verification against the one explicitly supplied CA.
		InsecureSkipVerify: true, //nolint:gosec -- replaced by VerifyConnection
		VerifyConnection: func(state tls.ConnectionState) error {
			if len(state.PeerCertificates) == 0 {
				return errors.New("MySQL TLS peer did not provide a certificate")
			}
			intermediates := x509.NewCertPool()
			for _, certificate := range state.PeerCertificates[1:] {
				intermediates.AddCert(certificate)
			}
			_, err := state.PeerCertificates[0].Verify(x509.VerifyOptions{
				Roots: roots, Intermediates: intermediates,
				KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
			})
			return err
		},
	}, nil
}

func readSourceConfig(path string) (sourceConfig, error) {
	contents, err := os.ReadFile(path)
	if err != nil {
		return sourceConfig{}, err
	}
	var source sourceConfig
	if err := json.Unmarshal(contents, &source); err != nil {
		return sourceConfig{}, fmt.Errorf("decode source configuration: %w", err)
	}
	if source.SchemaVersion != 1 || strings.TrimSpace(source.Host) == "" || source.Port == 0 ||
		strings.TrimSpace(source.Database) == "" || strings.TrimSpace(source.Username) == "" || source.ServerID < 2 {
		return sourceConfig{}, errors.New("source configuration is incomplete")
	}
	return source, nil
}

func readCatalog(path string) (map[string]tableDefinition, error) {
	contents, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var catalog dataCatalog
	if err := json.Unmarshal(contents, &catalog); err != nil {
		return nil, fmt.Errorf("decode data catalog: %w", err)
	}
	definitions := make(map[string]tableDefinition)
	for _, table := range catalog.Tables {
		if table.Disposition == "rebuild" {
			continue
		}
		columns := make([]catalogColumn, 0, len(table.Columns))
		for _, column := range table.Columns {
			if strings.TrimSpace(column.Name) == "" || strings.TrimSpace(column.DataType) == "" {
				return nil, fmt.Errorf("table %s contains an incomplete column definition", table.Table)
			}
			columns = append(columns, column)
		}
		keyColumns := stableKeyColumns(table.Indexes)
		if len(columns) == 0 || len(keyColumns) == 0 {
			return nil, fmt.Errorf("table %s has no columns or stable key", table.Table)
		}
		definitions[table.Table] = tableDefinition{Columns: columns, KeyColumns: keyColumns}
	}
	if len(definitions) == 0 {
		return nil, errors.New("data catalog contains no capturable tables")
	}
	return definitions, nil
}

func stableKeyColumns(indexes []catalogIndex) []string {
	for _, index := range indexes {
		if index.Name == "PRIMARY" && len(index.Columns) > 0 {
			return append([]string(nil), index.Columns...)
		}
	}
	for _, index := range indexes {
		if index.Unique && len(index.Columns) > 0 {
			return append([]string(nil), index.Columns...)
		}
	}
	return nil
}

func initializeCheckpoint(ctx context.Context, pool *pgxpool.Pool, requestedRun, streamName string) (string, checkpoint, error) {
	query := `SELECT id::text, metadata FROM migration.runs WHERE status = 'reconciled'`
	args := []any{}
	if requestedRun != "" {
		query += " AND id = $1::uuid"
		args = append(args, requestedRun)
	}
	query += " ORDER BY started_at DESC LIMIT 1"
	var runID string
	var metadataBytes []byte
	if err := pool.QueryRow(ctx, query, args...).Scan(&runID, &metadataBytes); err != nil {
		return "", checkpoint{}, fmt.Errorf("select reconciled run: %w", err)
	}
	var metadata runMetadata
	if err := json.Unmarshal(metadataBytes, &metadata); err != nil {
		return "", checkpoint{}, fmt.Errorf("decode run metadata: %w", err)
	}
	if metadata.SourcePosition == nil || metadata.SourcePosition.Type != "mysql-binlog" ||
		strings.TrimSpace(metadata.SourcePosition.File) == "" || metadata.SourcePosition.Position < 4 {
		return "", checkpoint{}, errors.New("migration run does not contain a valid MySQL binlog position")
	}

	start := checkpoint{File: metadata.SourcePosition.File, Position: metadata.SourcePosition.Position}
	var stored checkpoint
	err := pool.QueryRow(ctx, `SELECT source_file, source_position
FROM migration.delta_checkpoints WHERE run_id = $1::uuid AND stream_name = $2`, runID, streamName).
		Scan(&stored.File, &stored.Position)
	if err == nil {
		return runID, stored, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", checkpoint{}, fmt.Errorf("read delta checkpoint: %w", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO migration.delta_checkpoints (
    run_id, stream_name, source_file, source_position
) VALUES ($1::uuid, $2, $3, $4)
ON CONFLICT (run_id, stream_name) DO NOTHING`, runID, streamName, start.File, start.Position); err != nil {
		return "", checkpoint{}, fmt.Errorf("create delta checkpoint: %w", err)
	}
	return runID, start, nil
}

func (c *capturer) capture(ctx context.Context, streamer *replication.BinlogStreamer, idleTimeout time.Duration) error {
	for {
		eventContext := ctx
		cancel := func() {}
		if idleTimeout > 0 {
			eventContext, cancel = context.WithTimeout(ctx, idleTimeout)
		}
		event, err := streamer.GetEvent(eventContext)
		cancel()
		if errors.Is(err, context.DeadlineExceeded) && idleTimeout > 0 {
			return nil
		}
		if errors.Is(err, context.Canceled) && ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read binlog event: %w", err)
		}
		if err := c.handleEvent(ctx, event); err != nil {
			return err
		}
		if c.maxTransactions > 0 && c.transactions >= c.maxTransactions {
			return nil
		}
	}
}

func (c *capturer) handleEvent(ctx context.Context, event *replication.BinlogEvent) error {
	switch value := event.Event.(type) {
	case *replication.RotateEvent:
		c.currentFile = string(value.NextLogName)
	case *replication.RowsEvent:
		return c.captureRowsEvent(event, value)
	case *replication.XIDEvent:
		transactionID := fmt.Sprintf("xid:%d", value.XID)
		if err := c.flush(ctx, transactionID, event.Header); err != nil {
			return err
		}
	case *replication.QueryEvent:
		query := strings.TrimSpace(string(value.Query))
		upper := strings.ToUpper(query)
		switch upper {
		case "BEGIN":
			if len(c.pending) > 0 {
				return errors.New("received BEGIN while an uncommitted delta batch is pending")
			}
		case "COMMIT":
			if err := c.flush(ctx, fmt.Sprintf("query:%s:%d", c.currentFile, event.Header.LogPos), event.Header); err != nil {
				return err
			}
		case "ROLLBACK":
			c.pending = nil
			if err := c.advanceCheckpoint(ctx, event.Header, "rollback"); err != nil {
				return err
			}
		default:
			if class := classifyDDL(upper); class != "" && queryTargetsDatabase(string(value.Schema), query, c.database) {
				if err := c.captureSchemaEvent(ctx, event.Header, string(value.Schema), class, query); err != nil {
					return err
				}
			} else if len(c.pending) == 0 {
				if err := c.advanceCheckpoint(ctx, event.Header, "query"); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (c *capturer) captureRowsEvent(event *replication.BinlogEvent, rows *replication.RowsEvent) error {
	if rows.Table == nil || string(rows.Table.Schema) != c.database {
		return nil
	}
	tableName := string(rows.Table.Table)
	definition, allowed := c.definitions[tableName]
	if !allowed {
		return nil
	}
	operation := rows.Type().String()
	if operation != "insert" && operation != "update" && operation != "delete" {
		return fmt.Errorf("unsupported row event operation %q for %s", operation, tableName)
	}
	if operation == "update" && len(rows.Rows)%2 != 0 {
		return fmt.Errorf("update event for %s contains an odd number of row images", tableName)
	}

	step := 1
	if operation == "update" {
		step = 2
	}
	for rowIndex := 0; rowIndex < len(rows.Rows); rowIndex += step {
		before := rows.Rows[rowIndex]
		after := before
		if operation == "update" {
			after = rows.Rows[rowIndex+1]
		}
		beforeMap, err := mapRow(definition.Columns, before)
		if err != nil {
			return fmt.Errorf("map %s row before change: %w", tableName, err)
		}
		afterMap, err := mapRow(definition.Columns, after)
		if err != nil {
			return fmt.Errorf("map %s row after change: %w", tableName, err)
		}
		keySource := afterMap
		payload := afterMap
		if operation == "delete" {
			keySource = beforeMap
			payload = beforeMap
		} else if operation == "update" {
			keySource = beforeMap
			payload = map[string]any{"before": beforeMap, "after": afterMap}
		}
		sourceKey, err := buildSourceKey(definition.KeyColumns, keySource)
		if err != nil {
			return fmt.Errorf("build %s source key: %w", tableName, err)
		}
		eventIndex := rowIndex / step
		sourcePosition := fmt.Sprintf("%s:%d:%d", c.currentFile, event.Header.LogPos, eventIndex)
		hash, err := hashDelta(tableName, operation, sourceKey, payload, sourcePosition)
		if err != nil {
			return err
		}
		capturedAt := time.Unix(int64(event.Header.Timestamp), 0).UTC()
		if event.Header.Timestamp == 0 {
			capturedAt = time.Now().UTC()
		}
		c.pending = append(c.pending, deltaChange{
			SourcePosition: sourcePosition, TableName: tableName, Operation: operation,
			SourceKey: sourceKey, Payload: payload, EventSHA256: hash,
			CapturedAt: capturedAt, EventIndex: eventIndex,
			SourceServerID: event.Header.ServerID, SourceFile: c.currentFile,
			SourceLogPos: event.Header.LogPos,
		})
	}
	return nil
}

func mapRow(columns []catalogColumn, values []any) (map[string]any, error) {
	if len(values) != len(columns) {
		return nil, fmt.Errorf("row has %d values, catalog defines %d columns", len(values), len(columns))
	}
	row := make(map[string]any, len(columns))
	for index, column := range columns {
		value, err := normalizeColumnValue(column, values[index])
		if err != nil {
			return nil, fmt.Errorf("normalize column %s: %w", column.Name, err)
		}
		row[column.Name] = value
	}
	return row, nil
}

func normalizeColumnValue(column catalogColumn, value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	switch strings.ToLower(column.DataType) {
	case "enum":
		index, ok := integerValue(value)
		if !ok {
			return nil, fmt.Errorf("ENUM value has type %T", value)
		}
		values, err := parseStringTypeValues(column.ColumnType, "enum")
		if err != nil {
			return nil, err
		}
		if index == 0 {
			return "", nil
		}
		if index < 0 || index > int64(len(values)) {
			return nil, fmt.Errorf("ENUM index %d is outside 1..%d", index, len(values))
		}
		return values[index-1], nil
	case "set":
		mask, ok := integerValue(value)
		if !ok || mask < 0 {
			return nil, fmt.Errorf("SET value has invalid type or value %T", value)
		}
		values, err := parseStringTypeValues(column.ColumnType, "set")
		if err != nil {
			return nil, err
		}
		selected := make([]string, 0, len(values))
		for index, item := range values {
			if mask&(int64(1)<<index) != 0 {
				selected = append(selected, item)
			}
		}
		if mask>>len(values) != 0 {
			return nil, fmt.Errorf("SET bitmask %d exceeds %d declared values", mask, len(values))
		}
		return strings.Join(selected, ","), nil
	case "bit":
		number, ok := integerValue(value)
		if !ok || number < 0 {
			return nil, fmt.Errorf("BIT value has invalid type or value %T", value)
		}
		width := 1
		if _, err := fmt.Sscanf(strings.ToLower(column.ColumnType), "bit(%d)", &width); err != nil || width < 1 || width > 64 {
			return nil, fmt.Errorf("invalid BIT declaration %q", column.ColumnType)
		}
		byteCount := (width + 7) / 8
		encoded := make([]byte, byteCount)
		for index := byteCount - 1; index >= 0; index-- {
			encoded[index] = byte(number)
			number >>= 8
		}
		return normalizeValue(encoded), nil
	default:
		return normalizeValue(value), nil
	}
}

func integerValue(value any) (int64, bool) {
	switch typed := value.(type) {
	case int:
		return int64(typed), true
	case int8:
		return int64(typed), true
	case int16:
		return int64(typed), true
	case int32:
		return int64(typed), true
	case int64:
		return typed, true
	case uint:
		if uint64(typed) > uint64(^uint64(0)>>1) {
			return 0, false
		}
		return int64(typed), true
	case uint8:
		return int64(typed), true
	case uint16:
		return int64(typed), true
	case uint32:
		return int64(typed), true
	case uint64:
		if typed > uint64(^uint64(0)>>1) {
			return 0, false
		}
		return int64(typed), true
	default:
		return 0, false
	}
}

func parseStringTypeValues(declaration, expectedType string) ([]string, error) {
	declaration = strings.TrimSpace(declaration)
	prefix := strings.ToLower(expectedType) + "("
	if !strings.HasPrefix(strings.ToLower(declaration), prefix) || !strings.HasSuffix(declaration, ")") {
		return nil, fmt.Errorf("invalid %s declaration %q", strings.ToUpper(expectedType), declaration)
	}
	body := declaration[len(prefix) : len(declaration)-1]
	values := make([]string, 0)
	for position := 0; position < len(body); {
		for position < len(body) && (body[position] == ' ' || body[position] == ',') {
			position++
		}
		if position >= len(body) {
			break
		}
		if body[position] != '\'' {
			return nil, fmt.Errorf("invalid %s item at offset %d", strings.ToUpper(expectedType), position)
		}
		position++
		var value strings.Builder
		closed := false
		for position < len(body) {
			character := body[position]
			position++
			if character == '\\' && position < len(body) {
				value.WriteByte(body[position])
				position++
				continue
			}
			if character == '\'' {
				if position < len(body) && body[position] == '\'' {
					value.WriteByte('\'')
					position++
					continue
				}
				closed = true
				break
			}
			value.WriteByte(character)
		}
		if !closed {
			return nil, fmt.Errorf("unterminated %s item", strings.ToUpper(expectedType))
		}
		values = append(values, value.String())
		for position < len(body) && body[position] == ' ' {
			position++
		}
		if position < len(body) && body[position] != ',' {
			return nil, fmt.Errorf("invalid %s separator at offset %d", strings.ToUpper(expectedType), position)
		}
	}
	if len(values) == 0 {
		return nil, fmt.Errorf("%s declaration has no values", strings.ToUpper(expectedType))
	}
	return values, nil
}

func normalizeValue(value any) any {
	switch typed := value.(type) {
	case []byte:
		if utf8.Valid(typed) {
			return string(typed)
		}
		return map[string]any{"$binary_base64": base64.StdEncoding.EncodeToString(typed)}
	case time.Time:
		return typed.UTC().Format(time.RFC3339Nano)
	case fmt.Stringer:
		return typed.String()
	default:
		return value
	}
}

func buildSourceKey(columns []string, row map[string]any) (map[string]any, error) {
	key := make(map[string]any, len(columns))
	for _, column := range columns {
		value, exists := row[column]
		if !exists {
			return nil, fmt.Errorf("key column %s is missing", column)
		}
		key[column] = value
	}
	return key, nil
}

func hashDelta(table, operation string, key, payload map[string]any, position string) (string, error) {
	canonical, err := json.Marshal(map[string]any{
		"table": table, "operation": operation, "source_key": key,
		"payload": payload, "source_position": position,
	})
	if err != nil {
		return "", fmt.Errorf("encode delta event: %w", err)
	}
	hash := sha256.Sum256(canonical)
	return hex.EncodeToString(hash[:]), nil
}

func (c *capturer) flush(ctx context.Context, transactionID string, header *replication.EventHeader) error {
	hadRelevantChanges := len(c.pending) > 0
	tx, err := c.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return fmt.Errorf("begin delta transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	inserted := int64(0)
	for index, change := range c.pending {
		sourceKey, err := json.Marshal(change.SourceKey)
		if err != nil {
			return fmt.Errorf("encode delta source key: %w", err)
		}
		payload, err := json.Marshal(change.Payload)
		if err != nil {
			return fmt.Errorf("encode delta payload: %w", err)
		}
		result, err := tx.Exec(ctx, `
INSERT INTO migration.delta_events (
    run_id, source_position, table_name, operation, source_key, payload,
    event_sha256, captured_at, transaction_id, event_index,
    source_server_id, source_file, source_log_position
) VALUES ($1::uuid, $2, $3, $4, $5::jsonb, $6::jsonb, $7, $8, $9, $10, $11, $12, $13)
ON CONFLICT DO NOTHING`,
			c.runID, change.SourcePosition, change.TableName, change.Operation,
			string(sourceKey), string(payload), change.EventSHA256, change.CapturedAt,
			transactionID, index, change.SourceServerID, change.SourceFile, change.SourceLogPos,
		)
		if err != nil {
			return fmt.Errorf("insert delta event: %w", err)
		}
		inserted += result.RowsAffected()
	}
	if err := updateCheckpoint(ctx, tx, c.runID, c.streamName, c.currentFile,
		header.LogPos, header.ServerID, transactionID, inserted, header.Timestamp); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit captured deltas: %w", err)
	}
	if hadRelevantChanges {
		c.logger.Info("MySQL transaction captured",
			"run_id", c.runID,
			"transaction_id", transactionID,
			"events", len(c.pending),
			"inserted", inserted,
			"source_file", c.currentFile,
			"source_position", header.LogPos,
		)
	}
	c.pending = nil
	if hadRelevantChanges {
		c.transactions++
	}
	if c.heartbeats != nil {
		_ = c.heartbeats.Beat(ctx, c.heartbeatName, true, map[string]any{
			"stream": c.streamName, "source_file": c.currentFile,
			"source_position": header.LogPos, "transactions": c.transactions,
		})
	}
	return nil
}

func (c *capturer) advanceCheckpoint(ctx context.Context, header *replication.EventHeader, transactionID string) error {
	tx, err := c.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := updateCheckpoint(ctx, tx, c.runID, c.streamName, c.currentFile,
		header.LogPos, header.ServerID, transactionID, 0, header.Timestamp); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func updateCheckpoint(ctx context.Context, tx pgx.Tx, runID, streamName, file string,
	position, serverID uint32, transactionID string, inserted int64, timestamp uint32) error {
	eventAt := time.Unix(int64(timestamp), 0).UTC()
	if timestamp == 0 {
		eventAt = time.Now().UTC()
	}
	_, err := tx.Exec(ctx, `
INSERT INTO migration.delta_checkpoints (
    run_id, stream_name, source_file, source_position, source_server_id,
    last_transaction_id, captured_events, last_event_at, updated_at
) VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, CURRENT_TIMESTAMP)
ON CONFLICT (run_id, stream_name) DO UPDATE SET
    source_file = EXCLUDED.source_file,
    source_position = EXCLUDED.source_position,
    source_server_id = EXCLUDED.source_server_id,
    last_transaction_id = EXCLUDED.last_transaction_id,
    captured_events = migration.delta_checkpoints.captured_events + EXCLUDED.captured_events,
    last_event_at = EXCLUDED.last_event_at,
    updated_at = CURRENT_TIMESTAMP`,
		runID, streamName, file, position, serverID, transactionID, inserted, eventAt,
	)
	if err != nil {
		return fmt.Errorf("update delta checkpoint: %w", err)
	}
	return nil
}

func classifyDDL(upperQuery string) string {
	fields := strings.Fields(upperQuery)
	if len(fields) < 2 {
		return ""
	}
	verb := fields[0]
	objectIndex := 1
	if verb == "CREATE" && len(fields) > 3 && fields[1] == "OR" && fields[2] == "REPLACE" {
		objectIndex = 3
	}
	if objectIndex < len(fields) && fields[objectIndex] == "TEMPORARY" {
		objectIndex++
	}
	if objectIndex >= len(fields) {
		return ""
	}
	object := strings.Trim(fields[objectIndex], "`")
	allowedObjects := map[string]bool{
		"DATABASE": true, "TABLE": true, "INDEX": true, "VIEW": true,
		"TRIGGER": true, "PROCEDURE": true, "FUNCTION": true, "EVENT": true,
	}
	if !allowedObjects[object] {
		return ""
	}
	switch verb {
	case "ALTER":
		return "alter"
	case "CREATE":
		return "create"
	case "DROP":
		return "drop"
	case "RENAME":
		return "rename"
	case "TRUNCATE":
		return "truncate"
	default:
		return ""
	}
}

func queryTargetsDatabase(eventDatabase, statement, database string) bool {
	if strings.EqualFold(strings.TrimSpace(eventDatabase), strings.TrimSpace(database)) {
		return true
	}
	database = strings.ToLower(strings.TrimSpace(database))
	statement = strings.ToLower(statement)
	if database == "" {
		return false
	}
	return strings.Contains(statement, "`"+database+"`.") || strings.Contains(statement, database+".")
}

func (c *capturer) captureSchemaEvent(ctx context.Context, header *replication.EventHeader, database, class, statement string) error {
	statementHash := sha256.Sum256([]byte(statement))
	sourcePosition := fmt.Sprintf("%s:%d:ddl", c.currentFile, header.LogPos)
	capturedAt := time.Unix(int64(header.Timestamp), 0).UTC()
	if header.Timestamp == 0 {
		capturedAt = time.Now().UTC()
	}
	tx, err := c.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return fmt.Errorf("begin schema event transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `
INSERT INTO migration.delta_schema_events (
    run_id, source_position, source_file, source_log_position, database_name,
    statement_sha256, statement_class, captured_at
) VALUES ($1::uuid, $2, $3, $4, NULLIF($5, ''), $6, $7, $8)
ON CONFLICT (source_position) DO NOTHING`,
		c.runID, sourcePosition, c.currentFile, header.LogPos, database,
		hex.EncodeToString(statementHash[:]), class, capturedAt,
	); err != nil {
		return fmt.Errorf("insert schema event: %w", err)
	}
	if err := updateCheckpoint(ctx, tx, c.runID, c.streamName, c.currentFile,
		header.LogPos, header.ServerID, "ddl:"+sourcePosition, 0, header.Timestamp); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit schema event: %w", err)
	}
	c.logger.Warn("MySQL schema change captured for review",
		"run_id", c.runID,
		"class", class,
		"source_file", c.currentFile,
		"source_position", header.LogPos,
		"statement_sha256", hex.EncodeToString(statementHash[:]),
	)
	return nil
}

func sortedKeys(input map[string]any) []string {
	keys := make([]string, 0, len(input))
	for key := range input {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func parseUint32(value any) (uint32, error) {
	switch typed := value.(type) {
	case float64:
		return uint32(typed), nil
	case string:
		parsed, err := strconv.ParseUint(typed, 10, 32)
		return uint32(parsed), err
	default:
		return 0, fmt.Errorf("unsupported position type %T", value)
	}
}
