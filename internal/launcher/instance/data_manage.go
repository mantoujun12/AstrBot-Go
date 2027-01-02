package instance

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	_ "modernc.org/sqlite"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/lockcheck"
)

const dataDBFile = "data_v4.db"

// InstancePersona is a row from the AstrBot personas table.
type InstancePersona struct {
	PersonaID          string    `json:"persona_id"`
	SystemPrompt       string    `json:"system_prompt"`
	BeginDialogs       []string  `json:"begin_dialogs"`
	Tools              *[]string `json:"tools"`
	Skills             *[]string `json:"skills"`
	CustomErrorMessage *string   `json:"custom_error_message"`
	FolderID           *string   `json:"folder_id"`
	SortOrder          int64     `json:"sort_order"`
}

// InstanceCronJob is a row from the AstrBot cron_jobs table.
type InstanceCronJob struct {
	JobID          string         `json:"job_id"`
	Name           string         `json:"name"`
	Description    *string        `json:"description"`
	JobType        string         `json:"job_type"`
	CronExpression *string        `json:"cron_expression"`
	Timezone       *string        `json:"timezone"`
	Payload        map[string]any `json:"payload"`
	Enabled        bool           `json:"enabled"`
	Persistent     bool           `json:"persistent"`
	RunOnce        bool           `json:"run_once"`
	Status         *string        `json:"status"`
	LastRunAt      *string        `json:"last_run_at"`
	NextRunTime    *string        `json:"next_run_time"`
	LastError      *string        `json:"last_error"`
}

// InstancePersonaFolder is a persona folder row when the table exists.
type InstancePersonaFolder struct {
	FolderID    string  `json:"folder_id"`
	Name        string  `json:"name"`
	ParentID    *string `json:"parent_id"`
	Description *string `json:"description"`
	SortOrder   int64   `json:"sort_order"`
}

// InstanceKnowledgeBase is a knowledge base summary from kb.db.
type InstanceKnowledgeBase struct {
	KBID        string  `json:"kb_id"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Emoji       *string `json:"emoji"`
	DocCount    int64   `json:"doc_count"`
	ChunkCount  int64   `json:"chunk_count"`
	SizeBytes   uint64  `json:"size_bytes"`
}

// CopyInstanceDataRequest selects data to copy between instances.
type CopyInstanceDataRequest struct {
	SourceInstanceID  string   `json:"sourceInstanceId"`
	TargetInstanceIDs []string `json:"targetInstanceIds"`
	PersonaIDs        []string `json:"personaIds"`
	CronJobIDs        []string `json:"cronJobIds"`
	ConfigFiles       []string `json:"configFiles"`
	Overwrite         bool     `json:"overwrite"`
}

var personaWriteColumns = []string{"persona_id", "system_prompt", "begin_dialogs", "tools", "skills", "custom_error_message", "folder_id", "sort_order"}
var cronWriteColumns = []string{"job_id", "name", "description", "job_type", "cron_expression", "timezone", "payload", "enabled", "persistent", "run_once"}

func newDataUUID() string {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return fmt.Sprintf("%d", os.Getpid())
	}
	buffer[6] = (buffer[6] & 0x0f) | 0x40
	buffer[8] = (buffer[8] & 0x3f) | 0x80
	return fmt.Sprintf("%s-%s-%s-%s-%s", hex.EncodeToString(buffer[0:4]), hex.EncodeToString(buffer[4:6]), hex.EncodeToString(buffer[6:8]), hex.EncodeToString(buffer[8:10]), hex.EncodeToString(buffer[10:16]))
}

func openDataDB(dataDir string) (*sql.DB, error) {
	path := filepath.Join(dataDir, dataDBFile)
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, apperr.New(apperr.CodeConfig, map[string]string{
			"detail": "data_v4.db is required; this feature only supports AstrBot v4 data",
			"reason": "data_v4_missing",
		})
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, apperr.Io("Database operation failed: " + err.Error())
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		_ = db.Close()
		return nil, apperr.Io("Database operation failed: " + err.Error())
	}
	return db, nil
}

func ensureDBNotLocked(dataDir string) error {
	return lockcheck.EnsureTargetNotLocked([]string{filepath.Join(dataDir, dataDBFile)})
}

func tableExistsDB(db *sql.DB, table string) (bool, error) {
	var name string
	err := db.QueryRow("SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?", table).Scan(&name)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func ensureTableDB(db *sql.DB, table string) error {
	exists, err := tableExistsDB(db, table)
	if err != nil {
		return apperr.Io("Database operation failed: " + err.Error())
	}
	if !exists {
		return apperr.Config("Database table does not exist: " + table)
	}
	return nil
}

func tableColumnsDB(db *sql.DB, table string) ([]string, error) {
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return nil, apperr.Io("Database operation failed: " + err.Error())
	}
	defer func() { _ = rows.Close() }()
	columns := make([]string, 0)
	for rows.Next() {
		var cid int
		var name, columnType string
		var notNull, pk int
		var defaultValue any
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &pk); err != nil {
			return nil, apperr.Io("Database operation failed: " + err.Error())
		}
		columns = append(columns, name)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Io("Database operation failed: " + err.Error())
	}
	return columns, nil
}

func availableColumns(wanted, existing []string) []string {
	result := make([]string, 0, len(wanted))
	for _, column := range wanted {
		for _, present := range existing {
			if column == present {
				result = append(result, column)
				break
			}
		}
	}
	return result
}

func ensureRequiredColumns(columns, required []string) error {
	for _, name := range required {
		found := false
		for _, column := range columns {
			if column == name {
				found = true
				break
			}
		}
		if !found {
			return apperr.Config("Required column is missing: " + name)
		}
	}
	return nil
}

func upsertSQL(table string, columns []string, conflictKey string) string {
	placeholders := make([]string, len(columns))
	updates := make([]string, 0, len(columns))
	for i, column := range columns {
		placeholders[i] = "?"
		if column != conflictKey {
			updates = append(updates, column+"=excluded."+column)
		}
	}
	return fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s) ON CONFLICT(%s) DO UPDATE SET %s",
		table, strings.Join(columns, ", "), strings.Join(placeholders, ", "), conflictKey, strings.Join(updates, ", "))
}

func rowsToMaps(rows *sql.Rows) ([]map[string]any, error) {
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	result := make([]map[string]any, 0)
	for rows.Next() {
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return nil, err
		}
		row := make(map[string]any, len(columns))
		for i, column := range columns {
			row[column] = values[i]
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func cellText(row map[string]any, column string) *string {
	value, ok := row[column]
	if !ok || value == nil {
		return nil
	}
	switch typed := value.(type) {
	case string:
		return &typed
	case []byte:
		text := string(typed)
		return &text
	case int64:
		text := strconv.FormatInt(typed, 10)
		return &text
	case float64:
		text := strconv.FormatFloat(typed, 'f', -1, 64)
		return &text
	default:
		return nil
	}
}

func cellInt64(row map[string]any, column string, fallback int64) int64 {
	value, ok := row[column]
	if !ok || value == nil {
		return fallback
	}
	switch typed := value.(type) {
	case int64:
		return typed
	case float64:
		return int64(typed)
	case string:
		if parsed, err := strconv.ParseInt(typed, 10, 64); err == nil {
			return parsed
		}
	case []byte:
		if parsed, err := strconv.ParseInt(string(typed), 10, 64); err == nil {
			return parsed
		}
	}
	return fallback
}

func cellBool(row map[string]any, column string, fallback bool) bool {
	defaultValue := int64(0)
	if fallback {
		defaultValue = 1
	}
	return cellInt64(row, column, defaultValue) != 0
}

func cellJSONStringList(row map[string]any, column string) *[]string {
	text := cellText(row, column)
	if text == nil {
		return nil
	}
	var raw []any
	if err := json.Unmarshal([]byte(*text), &raw); err != nil {
		return nil
	}
	list := make([]string, 0, len(raw))
	for _, item := range raw {
		if str, ok := item.(string); ok {
			list = append(list, str)
		}
	}
	return &list
}

func cellJSONObject(row map[string]any, column string) map[string]any {
	text := cellText(row, column)
	if text == nil {
		return map[string]any{}
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(*text), &parsed); err != nil || parsed == nil {
		return map[string]any{}
	}
	return parsed
}

func ensureUnique(ids []string, label string) error {
	seen := make(map[string]bool)
	for _, id := range ids {
		if seen[id] {
			return apperr.Config("Duplicate " + label + ": " + id)
		}
		seen[id] = true
	}
	return nil
}

func deleteRowsDB(tx *sql.Tx, table, key string, ids []string) error {
	for _, id := range ids {
		if strings.TrimSpace(id) == "" {
			return apperr.Config("Field cannot be empty: " + key)
		}
		if _, err := tx.Exec(fmt.Sprintf("DELETE FROM %s WHERE %s = ?", table, key), id); err != nil {
			return apperr.Io("Database operation failed: " + err.Error())
		}
	}
	return nil
}

// ListPersonas returns all persona rows ordered by id.
func ListPersonas(dataDir string) ([]InstancePersona, error) {
	db, err := openDataDB(dataDir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	rows, err := db.Query("SELECT * FROM personas ORDER BY persona_id")
	if err != nil {
		return nil, apperr.Io("Database operation failed: " + err.Error())
	}
	defer func() { _ = rows.Close() }()
	maps, err := rowsToMaps(rows)
	if err != nil {
		return nil, apperr.Io("Database operation failed: " + err.Error())
	}
	personas := make([]InstancePersona, 0, len(maps))
	for _, row := range maps {
		id := cellText(row, "persona_id")
		if id == nil {
			slog.Warn("Skipped a persona row without persona_id")
			continue
		}
		prompt := ""
		if value := cellText(row, "system_prompt"); value != nil {
			prompt = *value
		}
		beginDialogs := []string{}
		if list := cellJSONStringList(row, "begin_dialogs"); list != nil {
			beginDialogs = *list
		}
		personas = append(personas, InstancePersona{
			PersonaID:          *id,
			SystemPrompt:       prompt,
			BeginDialogs:       beginDialogs,
			Tools:              cellJSONStringList(row, "tools"),
			Skills:             cellJSONStringList(row, "skills"),
			CustomErrorMessage: cellText(row, "custom_error_message"),
			FolderID:           cellText(row, "folder_id"),
			SortOrder:          cellInt64(row, "sort_order", 0),
		})
	}
	return personas, nil
}

func personaCell(persona InstancePersona, column string) (any, error) {
	switch column {
	case "persona_id":
		return persona.PersonaID, nil
	case "system_prompt":
		return persona.SystemPrompt, nil
	case "begin_dialogs":
		encoded, err := json.Marshal(persona.BeginDialogs)
		return string(encoded), err
	case "tools", "skills":
		var value any = nil
		if column == "tools" && persona.Tools != nil {
			encoded, err := json.Marshal(*persona.Tools)
			if err != nil {
				return nil, err
			}
			value = string(encoded)
		}
		if column == "skills" && persona.Skills != nil {
			encoded, err := json.Marshal(*persona.Skills)
			if err != nil {
				return nil, err
			}
			value = string(encoded)
		}
		return value, nil
	case "custom_error_message":
		if persona.CustomErrorMessage == nil {
			return nil, nil
		}
		return *persona.CustomErrorMessage, nil
	case "folder_id":
		if persona.FolderID == nil {
			return nil, nil
		}
		return *persona.FolderID, nil
	case "sort_order":
		return persona.SortOrder, nil
	default:
		return nil, nil
	}
}

func writePersonaRows(exec interface {
	Exec(query string, args ...any) (sql.Result, error)
}, personas []InstancePersona, tableColumns []string) error {
	columns := availableColumns(personaWriteColumns, tableColumns)
	if err := ensureRequiredColumns(columns, []string{"persona_id", "system_prompt"}); err != nil {
		return err
	}
	statement := upsertSQL("personas", columns, "persona_id")
	for _, persona := range personas {
		values := make([]any, 0, len(columns))
		for _, column := range columns {
			value, err := personaCell(persona, column)
			if err != nil {
				return apperr.Config("Failed to serialize JSON: " + err.Error())
			}
			values = append(values, value)
		}
		if _, err := exec.Exec(statement, values...); err != nil {
			return apperr.Io("Database operation failed: " + err.Error())
		}
	}
	return nil
}

// SavePersonas applies deletes then upserts in one transaction.
func SavePersonas(dataDir string, upserts []InstancePersona, deletes []string) error {
	if err := ensureDBNotLocked(dataDir); err != nil {
		return err
	}
	ids := make([]string, 0, len(upserts))
	for _, persona := range upserts {
		if strings.TrimSpace(persona.PersonaID) == "" {
			return apperr.Config("persona_id cannot be empty")
		}
		ids = append(ids, persona.PersonaID)
	}
	if err := ensureUnique(ids, "persona_id"); err != nil {
		return err
	}
	db, err := openDataDB(dataDir)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	if err := ensureTableDB(db, "personas"); err != nil {
		return err
	}
	columns, err := tableColumnsDB(db, "personas")
	if err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return apperr.Io("Database operation failed: " + err.Error())
	}
	if err := deleteRowsDB(tx, "personas", "persona_id", deletes); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := writePersonaRows(tx, upserts, columns); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return apperr.Io("Database operation failed: " + err.Error())
	}
	return nil
}

// ListCronJobs returns all cron job rows ordered by id.
func ListCronJobs(dataDir string) ([]InstanceCronJob, error) {
	db, err := openDataDB(dataDir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	rows, err := db.Query("SELECT * FROM cron_jobs ORDER BY id")
	if err != nil {
		return nil, apperr.Io("Database operation failed: " + err.Error())
	}
	defer func() { _ = rows.Close() }()
	maps, err := rowsToMaps(rows)
	if err != nil {
		return nil, apperr.Io("Database operation failed: " + err.Error())
	}
	jobs := make([]InstanceCronJob, 0, len(maps))
	for _, row := range maps {
		id := cellText(row, "job_id")
		if id == nil {
			slog.Warn("Skipped a cron job row without job_id")
			continue
		}
		name := ""
		if value := cellText(row, "name"); value != nil {
			name = *value
		}
		jobType := "basic"
		if value := cellText(row, "job_type"); value != nil {
			jobType = *value
		}
		jobs = append(jobs, InstanceCronJob{
			JobID:          *id,
			Name:           name,
			Description:    cellText(row, "description"),
			JobType:        jobType,
			CronExpression: cellText(row, "cron_expression"),
			Timezone:       cellText(row, "timezone"),
			Payload:        cellJSONObject(row, "payload"),
			Enabled:        cellBool(row, "enabled", true),
			Persistent:     cellBool(row, "persistent", true),
			RunOnce:        cellBool(row, "run_once", false),
			Status:         cellText(row, "status"),
			LastRunAt:      cellText(row, "last_run_at"),
			NextRunTime:    cellText(row, "next_run_time"),
			LastError:      cellText(row, "last_error"),
		})
	}
	return jobs, nil
}

func validateCronJobs(jobs []InstanceCronJob) error {
	ids := make([]string, 0, len(jobs))
	for _, job := range jobs {
		if strings.TrimSpace(job.JobID) == "" {
			return apperr.Config("job_id cannot be empty")
		}
		if strings.TrimSpace(job.Name) == "" {
			return apperr.Config("Cron job name cannot be empty")
		}
		if job.JobType != "basic" && job.JobType != "active_agent" {
			return apperr.Config("Unknown cron job type: " + job.JobType)
		}
		if job.Payload == nil {
			return apperr.Config("Cron job payload must be a JSON object")
		}
		ids = append(ids, job.JobID)
	}
	return ensureUnique(ids, "job_id")
}

func cronCell(job InstanceCronJob, column string) (any, error) {
	switch column {
	case "job_id":
		return job.JobID, nil
	case "name":
		return job.Name, nil
	case "description":
		if job.Description == nil {
			return nil, nil
		}
		return *job.Description, nil
	case "job_type":
		return job.JobType, nil
	case "cron_expression":
		if job.CronExpression == nil {
			return nil, nil
		}
		return *job.CronExpression, nil
	case "timezone":
		if job.Timezone == nil {
			return nil, nil
		}
		return *job.Timezone, nil
	case "payload":
		encoded, err := json.Marshal(job.Payload)
		if err != nil {
			return nil, apperr.Config("Failed to serialize JSON: " + err.Error())
		}
		return string(encoded), nil
	case "enabled":
		if job.Enabled {
			return 1, nil
		}
		return 0, nil
	case "persistent":
		if job.Persistent {
			return 1, nil
		}
		return 0, nil
	case "run_once":
		if job.RunOnce {
			return 1, nil
		}
		return 0, nil
	default:
		return nil, nil
	}
}

func writeCronRows(exec interface {
	Exec(query string, args ...any) (sql.Result, error)
}, jobs []InstanceCronJob, tableColumns []string) error {
	columns := availableColumns(cronWriteColumns, tableColumns)
	if err := ensureRequiredColumns(columns, []string{"job_id", "name"}); err != nil {
		return err
	}
	statement := upsertSQL("cron_jobs", columns, "job_id")
	for _, job := range jobs {
		values := make([]any, 0, len(columns))
		for _, column := range columns {
			value, err := cronCell(job, column)
			if err != nil {
				return err
			}
			values = append(values, value)
		}
		if _, err := exec.Exec(statement, values...); err != nil {
			return apperr.Io("Database operation failed: " + err.Error())
		}
	}
	return nil
}

// SaveCronJobs applies deletes then upserts in one transaction.
func SaveCronJobs(dataDir string, upserts []InstanceCronJob, deletes []string) error {
	if err := ensureDBNotLocked(dataDir); err != nil {
		return err
	}
	if err := validateCronJobs(upserts); err != nil {
		return err
	}
	db, err := openDataDB(dataDir)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	if err := ensureTableDB(db, "cron_jobs"); err != nil {
		return err
	}
	columns, err := tableColumnsDB(db, "cron_jobs")
	if err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return apperr.Io("Database operation failed: " + err.Error())
	}
	if err := deleteRowsDB(tx, "cron_jobs", "job_id", deletes); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := writeCronRows(tx, upserts, columns); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return apperr.Io("Database operation failed: " + err.Error())
	}
	return nil
}

// ListPersonaFolders returns persona folders, or an empty list on older
// schemas without the table.
func ListPersonaFolders(dataDir string) ([]InstancePersonaFolder, error) {
	db, err := openDataDB(dataDir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	exists, err := tableExistsDB(db, "persona_folders")
	if err != nil {
		return nil, apperr.Io("Database operation failed: " + err.Error())
	}
	if !exists {
		return []InstancePersonaFolder{}, nil
	}
	rows, err := db.Query("SELECT * FROM persona_folders ORDER BY sort_order, name")
	if err != nil {
		return nil, apperr.Io("Database operation failed: " + err.Error())
	}
	defer func() { _ = rows.Close() }()
	maps, err := rowsToMaps(rows)
	if err != nil {
		return nil, apperr.Io("Database operation failed: " + err.Error())
	}
	folders := make([]InstancePersonaFolder, 0, len(maps))
	for _, row := range maps {
		id := cellText(row, "folder_id")
		if id == nil {
			slog.Warn("Skipped a persona folder row without folder_id")
			continue
		}
		name := ""
		if value := cellText(row, "name"); value != nil {
			name = *value
		}
		folders = append(folders, InstancePersonaFolder{
			FolderID:    *id,
			Name:        name,
			ParentID:    cellText(row, "parent_id"),
			Description: cellText(row, "description"),
			SortOrder:   cellInt64(row, "sort_order", 0),
		})
	}
	return folders, nil
}

func dirSizeBytes(dir string) uint64 {
	var total uint64
	_ = filepath.WalkDir(dir, func(_ string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if entry.Type().IsRegular() {
			if info, err := entry.Info(); err == nil {
				total += uint64(info.Size())
			}
		}
		return nil
	})
	return total
}

// validateKnowledgeBaseID keeps a knowledge base ID within one child path
// component so Windows trailing-space and trailing-dot resolution cannot escape it.
func validateKnowledgeBaseID(kbID string) bool {
	if kbID == "" || strings.TrimSpace(kbID) != kbID {
		return false
	}
	if kbID == "." || kbID == ".." || strings.HasSuffix(kbID, ".") {
		return false
	}
	if strings.ContainsAny(kbID, "/\\:") {
		return false
	}
	for _, r := range kbID {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// knowledgeBaseDirectory joins kbID under kbRoot and verifies the lexical result stays inside it.
func knowledgeBaseDirectory(kbRoot, kbID string) (string, bool) {
	if !validateKnowledgeBaseID(kbID) {
		return "", false
	}
	dir := filepath.Join(kbRoot, kbID)
	rel, err := filepath.Rel(kbRoot, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	return dir, true
}

// ListKnowledgeBases returns knowledge base rows with on-disk directory sizes.
func ListKnowledgeBases(dataDir string) ([]InstanceKnowledgeBase, error) {
	kbRoot := filepath.Join(dataDir, "knowledge_base")
	dbPath := filepath.Join(kbRoot, "kb.db")
	if info, err := os.Stat(dbPath); err != nil || !info.Mode().IsRegular() {
		return []InstanceKnowledgeBase{}, nil
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, apperr.Io("Database operation failed: " + err.Error())
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		return nil, apperr.Io("Database operation failed: " + err.Error())
	}
	if err := ensureTableDB(db, "knowledge_bases"); err != nil {
		return nil, err
	}
	rows, err := db.Query("SELECT kb_id, kb_name, description, emoji, doc_count, chunk_count FROM knowledge_bases ORDER BY kb_name")
	if err != nil {
		return nil, apperr.Io("Database operation failed: " + err.Error())
	}
	defer func() { _ = rows.Close() }()
	bases := make([]InstanceKnowledgeBase, 0)
	for rows.Next() {
		var kbID, name string
		var description, emoji sql.NullString
		var docCount, chunkCount int64
		if err := rows.Scan(&kbID, &name, &description, &emoji, &docCount, &chunkCount); err != nil {
			return nil, apperr.Io("Database operation failed: " + err.Error())
		}
		base := InstanceKnowledgeBase{KBID: kbID, Name: name, DocCount: docCount, ChunkCount: chunkCount}
		if description.Valid {
			value := description.String
			base.Description = &value
		}
		if emoji.Valid {
			value := emoji.String
			base.Emoji = &value
		}
		bases = append(bases, base)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Io("Database operation failed: " + err.Error())
	}
	for index := range bases {
		dir, ok := knowledgeBaseDirectory(kbRoot, bases[index].KBID)
		if !ok {
			continue
		}
		bases[index].SizeBytes = dirSizeBytes(dir)
	}
	return bases, nil
}

// DeleteKnowledgeBase removes index rows first, then the on-disk directory.
func DeleteKnowledgeBase(dataDir, kbID string) error {
	if !validateKnowledgeBaseID(kbID) {
		return apperr.Config("Invalid knowledge base id: " + kbID)
	}
	kbRoot := filepath.Join(dataDir, "knowledge_base")
	dir, ok := knowledgeBaseDirectory(kbRoot, kbID)
	if !ok {
		return apperr.Config("Invalid knowledge base id: " + kbID)
	}
	dbPath := filepath.Join(kbRoot, "kb.db")
	if info, err := os.Stat(dbPath); err == nil && info.Mode().IsRegular() {
		if err := lockcheck.EnsureTargetNotLocked([]string{dbPath}); err != nil {
			return err
		}
		db, err := sql.Open("sqlite", dbPath)
		if err != nil {
			return apperr.Io("Database operation failed: " + err.Error())
		}
		defer func() { _ = db.Close() }()
		if _, err := db.Exec("PRAGMA busy_timeout = 5000"); err != nil {
			return apperr.Io("Database operation failed: " + err.Error())
		}
		tx, err := db.Begin()
		if err != nil {
			return apperr.Io("Database operation failed: " + err.Error())
		}
		for _, table := range []string{"kb_documents", "kb_media", "knowledge_bases"} {
			exists, err := tableExistsDB(db, table)
			if err != nil {
				_ = tx.Rollback()
				return apperr.Io("Database operation failed: " + err.Error())
			}
			if exists {
				if _, err := tx.Exec("DELETE FROM "+table+" WHERE kb_id = ?", kbID); err != nil {
					_ = tx.Rollback()
					return apperr.Io("Database operation failed: " + err.Error())
				}
			}
		}
		if err := tx.Commit(); err != nil {
			return apperr.Io("Database operation failed: " + err.Error())
		}
	}
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		if err := os.RemoveAll(dir); err != nil {
			return apperr.Io("Failed to delete knowledge base directory: " + err.Error())
		}
	}
	return nil
}

func rowExistsDB(tx *sql.Tx, table, key, value string) (bool, error) {
	var marker int
	err := tx.QueryRow(fmt.Sprintf("SELECT 1 FROM %s WHERE %s = ?", table, key), value).Scan(&marker)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, apperr.Io("Database operation failed: " + err.Error())
	}
	return true, nil
}

func selectedPersonas(dataDir string, ids []string) ([]InstancePersona, error) {
	if len(ids) == 0 {
		return []InstancePersona{}, nil
	}
	all, err := ListPersonas(dataDir)
	if err != nil {
		return nil, err
	}
	selected := make([]InstancePersona, 0, len(ids))
	for _, id := range ids {
		found := false
		for _, persona := range all {
			if persona.PersonaID == id {
				selected = append(selected, persona)
				found = true
				break
			}
		}
		if !found {
			return nil, apperr.Config("Persona not found in source instance: " + id)
		}
	}
	return selected, nil
}

func selectedCronJobs(dataDir string, ids []string) ([]InstanceCronJob, error) {
	if len(ids) == 0 {
		return []InstanceCronJob{}, nil
	}
	all, err := ListCronJobs(dataDir)
	if err != nil {
		return nil, err
	}
	selected := make([]InstanceCronJob, 0, len(ids))
	for _, id := range ids {
		found := false
		for _, job := range all {
			if job.JobID == id {
				selected = append(selected, job)
				found = true
				break
			}
		}
		if !found {
			return nil, apperr.Config("Cron job not found in source instance: " + id)
		}
	}
	return selected, nil
}

func copyToTarget(targetDir string, personas []InstancePersona, cronJobs []InstanceCronJob, configContents [][2]string, overwrite bool) error {
	if len(personas) > 0 || len(cronJobs) > 0 {
		if err := ensureDBNotLocked(targetDir); err != nil {
			return err
		}
		db, err := openDataDB(targetDir)
		if err != nil {
			return err
		}
		defer func() { _ = db.Close() }()
		if err := ensureTableDB(db, "personas"); err != nil {
			return err
		}
		if err := ensureTableDB(db, "cron_jobs"); err != nil {
			return err
		}
		personaColumns, err := tableColumnsDB(db, "personas")
		if err != nil {
			return err
		}
		cronColumns, err := tableColumnsDB(db, "cron_jobs")
		if err != nil {
			return err
		}
		tx, err := db.Begin()
		if err != nil {
			return apperr.Io("Database operation failed: " + err.Error())
		}
		for _, persona := range personas {
			if !overwrite {
				exists, err := rowExistsDB(tx, "personas", "persona_id", persona.PersonaID)
				if err != nil {
					_ = tx.Rollback()
					return err
				}
				if exists {
					continue
				}
			}
			if err := writePersonaRows(tx, []InstancePersona{persona}, personaColumns); err != nil {
				_ = tx.Rollback()
				return err
			}
		}
		copies := make([]InstanceCronJob, 0, len(cronJobs))
		for _, job := range cronJobs {
			copyJob := job
			copyJob.JobID = newDataUUID()
			copies = append(copies, copyJob)
		}
		if err := writeCronRows(tx, copies, cronColumns); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return apperr.Io("Database operation failed: " + err.Error())
		}
	}
	for _, pair := range configContents {
		name, content := pair[0], pair[1]
		if !overwrite {
			if info, err := os.Stat(filepath.Join(targetDir, filepath.FromSlash(name))); err == nil && info.Mode().IsRegular() {
				continue
			}
		}
		if err := WriteConfigFile(targetDir, name, content); err != nil {
			return err
		}
	}
	return nil
}

// CopyInstanceData copies selected personas, cron jobs, and config files from
// a source instance to each target.
func CopyInstanceData(request CopyInstanceDataRequest) error {
	for _, target := range request.TargetInstanceIDs {
		if target == request.SourceInstanceID {
			return apperr.Config("Copy target contains source instance")
		}
	}
	sourceDir, err := GetInstanceDataDir(request.SourceInstanceID)
	if err != nil {
		return err
	}
	personas, err := selectedPersonas(sourceDir, request.PersonaIDs)
	if err != nil {
		return err
	}
	cronJobs, err := selectedCronJobs(sourceDir, request.CronJobIDs)
	if err != nil {
		return err
	}
	configContents := make([][2]string, 0, len(request.ConfigFiles))
	for _, name := range request.ConfigFiles {
		content, err := ReadConfigFile(sourceDir, name)
		if err != nil {
			return err
		}
		configContents = append(configContents, [2]string{name, content})
	}
	for _, targetID := range request.TargetInstanceIDs {
		targetDir, err := GetInstanceDataDir(targetID)
		if err != nil {
			return err
		}
		if err := copyToTarget(targetDir, personas, cronJobs, configContents, request.Overwrite); err != nil {
			return err
		}
	}
	return nil
}
