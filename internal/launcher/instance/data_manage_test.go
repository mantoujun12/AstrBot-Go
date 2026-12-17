package instance

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

const testSchema = `CREATE TABLE personas (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	persona_id TEXT NOT NULL UNIQUE,
	system_prompt TEXT NOT NULL,
	begin_dialogs TEXT,
	tools TEXT,
	skills TEXT,
	custom_error_message TEXT,
	folder_id TEXT,
	sort_order INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE cron_jobs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	job_id TEXT NOT NULL UNIQUE,
	name TEXT NOT NULL,
	description TEXT,
	job_type TEXT NOT NULL,
	cron_expression TEXT,
	timezone TEXT,
	payload TEXT,
	enabled INTEGER NOT NULL DEFAULT 1,
	persistent INTEGER NOT NULL DEFAULT 1,
	run_once INTEGER NOT NULL DEFAULT 0,
	status TEXT,
	last_run_at TEXT,
	next_run_time TEXT,
	last_error TEXT
);`

func setupTestDataDir(t *testing.T, schema string) string {
	t.Helper()
	dir := t.TempDir()
	if schema != "" {
		db, err := sql.Open("sqlite", filepath.Join(dir, dataDBFile))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(schema); err != nil {
			t.Fatal(err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestMissingDataV4DBReportsStructuredReason(t *testing.T) {
	dir := t.TempDir()
	_, err := ListPersonas(dir)
	if err == nil {
		t.Fatal("missing db accepted")
	}
	appErr, ok := err.(interface{ Payload() map[string]string })
	if !ok || appErr.Payload()["reason"] != "data_v4_missing" {
		t.Fatalf("error = %v, payload = %#v", err, appErr)
	}
}

func TestSavePersonasIsIdempotentAndSupportsDelete(t *testing.T) {
	dir := setupTestDataDir(t, testSchema)
	personas := []InstancePersona{
		{PersonaID: "p1", SystemPrompt: "one", BeginDialogs: []string{"hi"}},
		{PersonaID: "p2", SystemPrompt: "two", BeginDialogs: []string{}},
	}
	if err := SavePersonas(dir, personas, nil); err != nil {
		t.Fatal(err)
	}
	personas[0].SystemPrompt = "one-edited"
	if err := SavePersonas(dir, personas, nil); err != nil {
		t.Fatal(err)
	}
	list, err := ListPersonas(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].SystemPrompt != "one-edited" {
		t.Fatalf("personas = %+v", list)
	}
	if err := SavePersonas(dir, []InstancePersona{{PersonaID: "p1", SystemPrompt: "three"}}, []string{"p1"}); err != nil {
		t.Fatal(err)
	}
	list, _ = ListPersonas(dir)
	if len(list) != 2 {
		t.Fatalf("delete+upsert should win, got %+v", list)
	}
	if err := SavePersonas(dir, nil, []string{"p1"}); err != nil {
		t.Fatal(err)
	}
	list, _ = ListPersonas(dir)
	if len(list) != 1 || list[0].PersonaID != "p2" {
		t.Fatalf("after delete = %+v", list)
	}
}

func TestSavePersonasSupportsOlderSchema(t *testing.T) {
	schema := `CREATE TABLE personas (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		persona_id TEXT NOT NULL UNIQUE,
		system_prompt TEXT NOT NULL,
		begin_dialogs TEXT,
		tools TEXT
	);`
	dir := setupTestDataDir(t, schema)
	if err := SavePersonas(dir, []InstancePersona{{PersonaID: "new", SystemPrompt: "added"}}, nil); err != nil {
		t.Fatal(err)
	}
	list, err := ListPersonas(dir)
	if err != nil || len(list) != 1 || list[0].PersonaID != "new" {
		t.Fatalf("list = %+v, err = %v", list, err)
	}
}

func TestSaveCronJobsPreservesRuntimeColumns(t *testing.T) {
	dir := setupTestDataDir(t, testSchema)
	job := InstanceCronJob{
		JobID: "job-1", Name: "daily", JobType: "basic", Payload: map[string]any{"prompt": "hi"},
		Enabled: true, Persistent: true,
	}
	if err := SaveCronJobs(dir, []InstanceCronJob{job}, nil); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, dataDBFile))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE cron_jobs SET status = 'running', last_error = 'boom' WHERE job_id = 'job-1'"); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	job.Name = "renamed"
	if err := SaveCronJobs(dir, []InstanceCronJob{job}, nil); err != nil {
		t.Fatal(err)
	}
	jobs, err := ListCronJobs(dir)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("jobs = %+v, err = %v", jobs, err)
	}
	if jobs[0].Name != "renamed" || jobs[0].Status == nil || *jobs[0].Status != "running" || jobs[0].LastError == nil || *jobs[0].LastError != "boom" {
		t.Fatalf("job = %+v", jobs[0])
	}
}

func TestSaveCronJobsRejectsInvalidPayloadAndType(t *testing.T) {
	dir := setupTestDataDir(t, testSchema)
	badPayload := InstanceCronJob{JobID: "job-1", Name: "bad", JobType: "basic", Payload: nil}
	if err := SaveCronJobs(dir, []InstanceCronJob{badPayload}, nil); err == nil {
		t.Fatal("nil payload accepted")
	}
	badType := InstanceCronJob{JobID: "job-2", Name: "typed", JobType: "unknown", Payload: map[string]any{}}
	if err := SaveCronJobs(dir, []InstanceCronJob{badType}, nil); err == nil {
		t.Fatal("unknown job type accepted")
	}
}

func TestKnowledgeBaseListAndDelete(t *testing.T) {
	dir := t.TempDir()
	kbRoot := filepath.Join(dir, "knowledge_base")
	if err := os.MkdirAll(filepath.Join(kbRoot, "kb-1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(kbRoot, "kb-1", "doc.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(kbRoot, "kb.db"))
	if err != nil {
		t.Fatal(err)
	}
	schema := `CREATE TABLE knowledge_bases (kb_id TEXT PRIMARY KEY, kb_name TEXT, description TEXT, emoji TEXT, doc_count INTEGER, chunk_count INTEGER);
CREATE TABLE kb_documents (kb_id TEXT);
CREATE TABLE kb_media (kb_id TEXT);
INSERT INTO knowledge_bases VALUES ('kb-1', 'KB One', NULL, 'E', 1, 2);
INSERT INTO kb_documents VALUES ('kb-1');`
	if _, err := db.Exec(schema); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	bases, err := ListKnowledgeBases(dir)
	if err != nil || len(bases) != 1 || bases[0].KBID != "kb-1" || bases[0].SizeBytes != 5 {
		t.Fatalf("bases = %+v, err = %v", bases, err)
	}
	if err := DeleteKnowledgeBase(dir, "kb-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(kbRoot, "kb-1")); !os.IsNotExist(err) {
		t.Fatalf("kb directory survived: %v", err)
	}
	bases, err = ListKnowledgeBases(dir)
	if err != nil || len(bases) != 0 {
		t.Fatalf("bases after delete = %+v, err = %v", bases, err)
	}
}
