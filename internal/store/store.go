package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/fadyelgendy/tickbox/internal/model"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Store struct {
	DB *sql.DB
	// attachDir holds files attached to tasks, next to the database.
	attachDir string
}

func Open(path string) (*Store, error) {
	if path == "" {
		return nil, errors.New("database path is empty")
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create data directory: %w", err)
		}
	}
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)
	s := &Store{DB: db, attachDir: filepath.Join(filepath.Dir(path), "attachments")}
	if err := s.Migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	s.pruneAttachments(context.Background())
	return s, nil
}

func (s *Store) Close() error { return s.DB.Close() }

func (s *Store) Migrate(ctx context.Context) error {
	if _, err := s.DB.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version TEXT PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		return fmt.Errorf("create migration table: %w", err)
	}
	entries, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(entries)
	for _, name := range entries {
		version := strings.TrimSuffix(filepath.Base(name), ".sql")
		var exists int
		if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version = ?)`, version).Scan(&exists); err != nil {
			return err
		}
		if exists == 1 {
			continue
		}
		sqlBytes, err := migrations.ReadFile(name)
		if err != nil {
			return err
		}
		tx, err := s.DB.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		// The modernc driver executes statements separated by semicolons in one call.
		if _, err := tx.ExecContext(ctx, string(sqlBytes)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations(version, applied_at) VALUES (?, ?)`, version, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func now() time.Time { return time.Now().UTC().Truncate(time.Second) }

func timeString(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func nullableTimeString(t *time.Time) any {
	if t == nil || t.IsZero() {
		return nil
	}
	return timeString(*t)
}

func scanTime(value any) (time.Time, error) {
	switch v := value.(type) {
	case time.Time:
		return v, nil
	case string:
		return time.Parse(time.RFC3339Nano, v)
	case []byte:
		return time.Parse(time.RFC3339Nano, string(v))
	default:
		return time.Time{}, fmt.Errorf("unsupported time %T", value)
	}
}

func nullableScanTime(value any) (*time.Time, error) {
	if value == nil {
		return nil, nil
	}
	t, err := scanTime(value)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *Store) Projects(ctx context.Context) ([]model.Project, error) {
	rows, err := s.DB.QueryContext(ctx, `
SELECT p.id, p.name, p.position, p.created_at,
       (SELECT COUNT(*) FROM tasks t WHERE t.project_id=p.id AND t.status <> 'done') AS open_count,
       (SELECT COUNT(*) FROM tasks t WHERE t.project_id=p.id) AS task_count,
       p.source_path, p.agent_rules, p.agent_access, p.agent_session
FROM projects p ORDER BY p.position, p.name`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []model.Project
	for rows.Next() {
		var p model.Project
		var created any
		if err := rows.Scan(&p.ID, &p.Name, &p.Position, &created, &p.OpenCount, &p.TaskCount, &p.SourcePath, &p.AgentRules, &p.AgentAccess, &p.AgentSession); err != nil {
			return nil, err
		}
		p.CreatedAt, err = scanTime(created)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) Tags(ctx context.Context) ([]model.Tag, error) {
	// Only tags used by at least one task are listed; unused tags stay in
	// the table so they keep their colour if they're used again.
	rows, err := s.DB.QueryContext(ctx, `
SELECT id, name, color FROM tags
WHERE EXISTS (SELECT 1 FROM task_tags tt WHERE tt.tag_id = tags.id)
ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []model.Tag
	for rows.Next() {
		var t model.Tag
		if err := rows.Scan(&t.ID, &t.Name, &t.Color); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func taskQuery(filter TaskFilter) (string, []any) {
	where := []string{"1=1"}
	args := []any{}
	if filter.ProjectID != nil {
		where = append(where, "t.project_id = ?")
		args = append(args, *filter.ProjectID)
	}
	if filter.ProjectName != "" {
		where = append(where, "EXISTS (SELECT 1 FROM projects p WHERE p.id=t.project_id AND p.name = ?)")
		args = append(args, filter.ProjectName)
	}
	switch filter.View {
	case ViewToday:
		where = append(where, `(t.status <> 'done' AND t.due_at IS NOT NULL AND date(t.due_at,'localtime') <= date('now','localtime'))`)
	case ViewUpcoming:
		where = append(where, `(t.status <> 'done' AND t.due_at IS NOT NULL AND date(t.due_at,'localtime') > date('now','localtime'))`)
	case ViewDone:
		where = append(where, `t.status = 'done'`)
	default:
		if filter.HideDone {
			where = append(where, `t.status <> 'done'`)
		}
	}
	if filter.Tag != "" {
		where = append(where, `EXISTS (SELECT 1 FROM task_tags tt JOIN tags tg ON tg.id=tt.tag_id WHERE tt.task_id=t.id AND tg.name = ?)`)
		args = append(args, strings.TrimPrefix(filter.Tag, "#"))
	}
	if filter.Query != "" {
		termClauses := make([]string, 0)
		for _, term := range strings.Fields(filter.Query) {
			pattern := "%" + term + "%"
			termClauses = append(termClauses, `(t.title LIKE ? OR t.notes LIKE ? OR EXISTS (
SELECT 1 FROM task_tags tt JOIN tags tg ON tg.id=tt.tag_id WHERE tt.task_id=t.id AND tg.name LIKE ?
))`)
			args = append(args, pattern, pattern, pattern)
		}
		where = append(where, "("+strings.Join(termClauses, " OR ")+")")
	}
	doneLast := "CASE WHEN t.status = 'done' THEN 1 ELSE 0 END"
	orderBy := "ORDER BY " + doneLast + ", COALESCE(t.due_at, '9999'), t.priority DESC, t.created_at DESC, t.id DESC"
	switch filter.Sort {
	case SortPriority:
		orderBy = "ORDER BY " + doneLast + ", t.priority DESC, COALESCE(t.due_at, '9999'), t.created_at DESC"
	case SortCreated:
		orderBy = "ORDER BY " + doneLast + ", t.created_at DESC, t.id DESC"
	case SortTitle:
		orderBy = "ORDER BY " + doneLast + ", t.title COLLATE NOCASE, t.id"
	}
	return "SELECT " + taskColumns + " FROM tasks t JOIN projects p ON p.id=t.project_id WHERE " + strings.Join(where, " AND ") + " " + orderBy, args
}

const taskColumns = `t.id, t.project_id, p.name, t.title, t.notes, t.priority, t.status, t.due_at, t.created_at, t.updated_at, t.completed_at, t.pending_agent, t.agent_skills`

type View string

const (
	ViewAll      View = "all"
	ViewToday    View = "today"
	ViewUpcoming View = "upcoming"
	ViewDone     View = "done"
)

type Sort string

const (
	SortDue      Sort = "due"
	SortPriority Sort = "priority"
	SortCreated  Sort = "created"
	SortTitle    Sort = "title"
)

type TaskFilter struct {
	ProjectID   *int64
	ProjectName string
	View        View
	Query       string
	Tag         string
	HideDone    bool
	Sort        Sort
	AllProjects bool
}

func (s *Store) Tasks(ctx context.Context, filter TaskFilter) ([]model.Task, error) {
	query, args := taskQuery(filter)
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var tasks []model.Task
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range tasks {
		if err := s.loadTaskRelations(ctx, &tasks[i]); err != nil {
			return nil, err
		}
	}
	return tasks, nil
}

type rowScanner interface{ Scan(dest ...any) error }

func scanTask(r rowScanner) (model.Task, error) {
	var t model.Task
	var priority int
	var status string
	var due, created, updated, completed any
	var skills string
	if err := r.Scan(&t.ID, &t.ProjectID, &t.ProjectName, &t.Title, &t.Notes, &priority, &status, &due, &created, &updated, &completed, &t.PendingAgent, &skills); err != nil {
		return t, err
	}
	t.Skills = splitSkills(skills)
	t.Priority = model.Priority(priority)
	t.Status = model.Status(status)
	var err error
	if t.DueAt, err = nullableScanTime(due); err != nil {
		return t, err
	}
	if t.CreatedAt, err = scanTime(created); err != nil {
		return t, err
	}
	if t.UpdatedAt, err = scanTime(updated); err != nil {
		return t, err
	}
	if t.CompletedAt, err = nullableScanTime(completed); err != nil {
		return t, err
	}
	return t, nil
}

func (s *Store) loadTaskRelations(ctx context.Context, t *model.Task) error {
	tagRows, err := s.DB.QueryContext(ctx, `SELECT g.id, g.name, g.color FROM tags g JOIN task_tags tt ON tt.tag_id=g.id WHERE tt.task_id=? ORDER BY g.name`, t.ID)
	if err != nil {
		return err
	}
	for tagRows.Next() {
		var tag model.Tag
		if err := tagRows.Scan(&tag.ID, &tag.Name, &tag.Color); err != nil {
			_ = tagRows.Close()
			return err
		}
		t.Tags = append(t.Tags, tag)
	}
	if err := tagRows.Err(); err != nil {
		_ = tagRows.Close()
		return err
	}
	if err := tagRows.Close(); err != nil {
		return err
	}

	subRows, err := s.DB.QueryContext(ctx, `SELECT id, task_id, title, done, position FROM subtasks WHERE task_id=? ORDER BY position, id`, t.ID)
	if err != nil {
		return err
	}
	for subRows.Next() {
		var sub model.Subtask
		if err := subRows.Scan(&sub.ID, &sub.TaskID, &sub.Title, &sub.Done, &sub.Position); err != nil {
			_ = subRows.Close()
			return err
		}
		t.Subtasks = append(t.Subtasks, sub)
	}
	if err := subRows.Err(); err != nil {
		_ = subRows.Close()
		return err
	}
	if err := subRows.Close(); err != nil {
		return err
	}

	entries, err := s.TimeEntries(ctx, t.ID)
	if err != nil {
		return err
	}
	t.TimeEntries = entries
	run, err := s.LatestAgentRun(ctx, t.ID)
	if err != nil {
		return err
	}
	t.AgentRun = run
	if t.Question, err = s.PendingQuestion(ctx, t.ID); err != nil {
		return err
	}
	if t.Attachments, err = s.Attachments(ctx, t.ID); err != nil {
		return err
	}
	return nil
}

func (s *Store) Task(ctx context.Context, id int64) (model.Task, error) {
	row := s.DB.QueryRowContext(ctx, "SELECT "+taskColumns+" FROM tasks t JOIN projects p ON p.id=t.project_id WHERE t.id=?", id)
	t, err := scanTask(row)
	if err != nil {
		return model.Task{}, err
	}
	if err := s.loadTaskRelations(ctx, &t); err != nil {
		return model.Task{}, err
	}
	return t, nil
}

func (s *Store) ProjectByName(ctx context.Context, name string) (model.Project, error) {
	var p model.Project
	var created any
	err := s.DB.QueryRowContext(ctx, `SELECT id, name, position, created_at, source_path, agent_rules, agent_access, agent_session FROM projects WHERE name=? COLLATE NOCASE`, name).Scan(&p.ID, &p.Name, &p.Position, &created, &p.SourcePath, &p.AgentRules, &p.AgentAccess, &p.AgentSession)
	if err != nil {
		return model.Project{}, err
	}
	p.CreatedAt, err = scanTime(created)
	return p, err
}

// ProjectByID returns one project, including its open task count.
func (s *Store) ProjectByID(ctx context.Context, id int64) (model.Project, error) {
	var p model.Project
	var created any
	err := s.DB.QueryRowContext(ctx, `
SELECT p.id, p.name, p.position, p.created_at,
       (SELECT COUNT(*) FROM tasks t WHERE t.project_id=p.id AND t.status <> 'done'),
       p.source_path, p.agent_rules, p.agent_access, p.agent_session
FROM projects p WHERE p.id=?`, id).Scan(&p.ID, &p.Name, &p.Position, &created, &p.OpenCount, &p.SourcePath, &p.AgentRules, &p.AgentAccess, &p.AgentSession)
	if err != nil {
		return model.Project{}, err
	}
	p.CreatedAt, err = scanTime(created)
	return p, err
}

// DefaultProjectName is the project made for a task saved without one
// when no project exists yet.
const DefaultProjectName = "General"

// DefaultProject is the project a task without one goes to: the first
// project in the sidebar, or a new "General" project if there are none.
func (s *Store) DefaultProject(ctx context.Context) (int64, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM projects ORDER BY position, name LIMIT 1`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return s.ensureProject(ctx, DefaultProjectName)
	}
	return id, err
}

func (s *Store) ensureProject(ctx context.Context, name string) (int64, error) {
	if strings.TrimSpace(name) == "" {
		return s.DefaultProject(ctx)
	}
	var id int64
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM projects WHERE name=? COLLATE NOCASE`, name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	var position int
	if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(position),-1)+1 FROM projects`).Scan(&position); err != nil {
		return 0, err
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO projects(name, position, created_at) VALUES (?,?,?)`, name, position, timeString(now()))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func normalizeTagNames(values []string) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, raw := range values {
		name := strings.TrimPrefix(strings.TrimSpace(raw), "#")
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, name)
	}
	return out
}

func (s *Store) ensureTags(ctx context.Context, names []string) ([]model.Tag, error) {
	var out []model.Tag
	for _, name := range normalizeTagNames(names) {
		var tag model.Tag
		err := s.DB.QueryRowContext(ctx, `SELECT id,name,color FROM tags WHERE name=? COLLATE NOCASE`, name).Scan(&tag.ID, &tag.Name, &tag.Color)
		if err == nil {
			out = append(out, tag)
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		color := tagColor(len(out))
		res, err := s.DB.ExecContext(ctx, `INSERT INTO tags(name,color) VALUES (?,?)`, name, color)
		if err != nil {
			// Another writer may have inserted it concurrently.
			err2 := s.DB.QueryRowContext(ctx, `SELECT id,name,color FROM tags WHERE name=? COLLATE NOCASE`, name).Scan(&tag.ID, &tag.Name, &tag.Color)
			if err2 == nil {
				out = append(out, tag)
				continue
			}
			return nil, err
		}
		tag.ID, _ = res.LastInsertId()
		tag.Name, tag.Color = name, color
		out = append(out, tag)
	}
	return out, nil
}

func tagColor(i int) string {
	colors := []string{"#8AB4F8", "#7DD3C0", "#F5C26B", "#B392F0", "#F38BA8"}
	return colors[i%len(colors)]
}

func replaceRelations(ctx context.Context, tx *sql.Tx, taskID int64, tags []model.Tag, subtasks []model.Subtask) error {
	// A nil tag list means this call only replaces subtasks and must leave tags intact.
	if tags != nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM task_tags WHERE task_id=?`, taskID); err != nil {
			return err
		}
	}
	for _, tag := range tags {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO task_tags(task_id,tag_id) VALUES (?,?)`, taskID, tag.ID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM subtasks WHERE task_id=?`, taskID); err != nil {
		return err
	}
	for i, sub := range subtasks {
		if _, err := tx.ExecContext(ctx, `INSERT INTO subtasks(task_id,title,done,position) VALUES (?,?,?,?)`, taskID, sub.Title, sub.Done, i); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) CreateTask(ctx context.Context, t *model.Task, tagNames []string) error {
	if strings.TrimSpace(t.Title) == "" {
		return errors.New("task title is required")
	}
	projectID := t.ProjectID
	if projectID == 0 {
		var err error
		projectID, err = s.ensureProject(ctx, t.ProjectName)
		if err != nil {
			return err
		}
	}
	tags, err := s.ensureTags(ctx, tagNames)
	if err != nil {
		return err
	}
	ts := now()
	if t.Status == model.StatusDone && t.CompletedAt == nil {
		t.CompletedAt = &ts
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO tasks(project_id,title,notes,priority,status,due_at,created_at,updated_at,completed_at,agent_skills) VALUES (?,?,?,?,?,?,?,?,?,?)`,
		projectID, t.Title, t.Notes, int(t.Priority), string(t.Status), nullableTimeString(t.DueAt), timeString(ts), timeString(ts), nullableTimeString(t.CompletedAt), joinSkills(t.Skills))
	if err != nil {
		return err
	}
	t.ID, _ = res.LastInsertId()
	t.ProjectID = projectID
	t.CreatedAt, t.UpdatedAt = ts, ts
	t.Tags = tags
	return s.replaceTaskRelations(ctx, t.ID, t.Tags, t.Subtasks)
}

func (s *Store) replaceTaskRelations(ctx context.Context, taskID int64, tags []model.Tag, subs []model.Subtask) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := replaceRelations(ctx, tx, taskID, tags, subs); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (s *Store) UpdateTask(ctx context.Context, t *model.Task, tagNames []string) error {
	if strings.TrimSpace(t.Title) == "" {
		return errors.New("task title is required")
	}
	projectID := t.ProjectID
	if projectID == 0 && t.ProjectName != "" {
		var err error
		projectID, err = s.ensureProject(ctx, t.ProjectName)
		if err != nil {
			return err
		}
	}
	if projectID == 0 {
		if err := s.DB.QueryRowContext(ctx, `SELECT project_id FROM tasks WHERE id=?`, t.ID).Scan(&projectID); err != nil {
			return err
		}
	}
	tags, err := s.ensureTags(ctx, tagNames)
	if err != nil {
		return err
	}
	if tags == nil {
		tags = []model.Tag{}
	}
	// Ticking the last open subtask in an edit finishes the task, but a task
	// reopened with everything already ticked stays open.
	// While an agent is still working on the task it stays open; the run
	// completes it when it finishes.
	if t.Status != model.StatusDone && allDone(t.Subtasks) {
		wasDone, err := s.allSubtasksDone(ctx, t.ID)
		if err != nil {
			return err
		}
		busy, err := s.AgentActive(ctx, t.ID)
		if err != nil {
			return err
		}
		if !wasDone && !busy {
			t.Status = model.StatusDone
		}
	}
	ts := now()
	if t.Status == model.StatusDone && t.CompletedAt == nil {
		t.CompletedAt = &ts
	}
	if t.Status != model.StatusDone {
		t.CompletedAt = nil
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE tasks SET project_id=?, title=?, notes=?, priority=?, status=?, due_at=?, updated_at=?, completed_at=? WHERE id=?`,
		projectID, t.Title, t.Notes, int(t.Priority), string(t.Status), nullableTimeString(t.DueAt), timeString(ts), nullableTimeString(t.CompletedAt), t.ID)
	if err != nil {
		return err
	}
	t.ProjectID, t.UpdatedAt = projectID, ts
	t.Tags = tags
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := replaceRelations(ctx, tx, t.ID, tags, t.Subtasks); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if t.Status == model.StatusDone {
		return s.stopTaskTimer(ctx, t.ID)
	}
	return nil
}

// DeleteTask deletes a task. Its attached files are kept for a day so
// RestoreTask can bring them back.
func (s *Store) DeleteTask(ctx context.Context, id int64) error {
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM tasks WHERE id=?`, id); err != nil {
		return err
	}
	s.markAttachmentsDeleted(id)
	return nil
}

func (s *Store) SetStatus(ctx context.Context, id int64, status model.Status) error {
	var completed any
	ts := timeString(now())
	if status == model.StatusDone {
		completed = ts
	}
	// A finished task no longer waits for an agent.
	if _, err := s.DB.ExecContext(ctx, `UPDATE tasks SET status=?, updated_at=?, completed_at=?, pending_agent=CASE WHEN ?='done' THEN '' ELSE pending_agent END WHERE id=?`, string(status), ts, completed, string(status), id); err != nil {
		return err
	}
	if status == model.StatusDone {
		return s.stopTaskTimer(ctx, id)
	}
	return nil
}

func (s *Store) SetPriority(ctx context.Context, id int64, priority model.Priority) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE tasks SET priority=?, updated_at=? WHERE id=?`, int(priority), timeString(now()), id)
	return err
}

func (s *Store) MoveTask(ctx context.Context, id, projectID int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE tasks SET project_id=?, updated_at=? WHERE id=?`, projectID, timeString(now()), id)
	return err
}

func (s *Store) RestoreTask(ctx context.Context, original model.Task) error {
	projectID := original.ProjectID
	if projectID == 0 {
		var err error
		projectID, err = s.ensureProject(ctx, original.ProjectName)
		if err != nil {
			return err
		}
	}
	tags, err := s.ensureTags(ctx, tagNames(original.Tags))
	if err != nil {
		return err
	}
	if tags == nil {
		// Non-nil so replaceRelations clears tags added since the snapshot.
		tags = []model.Tag{}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `UPDATE tasks SET project_id=?, title=?, notes=?, priority=?, status=?, due_at=?, created_at=?, updated_at=?, completed_at=?, pending_agent=?, agent_skills=? WHERE id=?`,
		projectID, original.Title, original.Notes, int(original.Priority), string(original.Status), nullableTimeString(original.DueAt), timeString(original.CreatedAt), timeString(original.UpdatedAt), nullableTimeString(original.CompletedAt), original.PendingAgent, joinSkills(original.Skills), original.ID)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		// The task was deleted: recreate it along with its time log. A
		// session that was running when it was deleted is restored stopped
		// at the moment of deletion rather than left running.
		if _, err := tx.ExecContext(ctx, `INSERT INTO tasks(id,project_id,title,notes,priority,status,due_at,created_at,updated_at,completed_at,pending_agent,agent_skills) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
			original.ID, projectID, original.Title, original.Notes, int(original.Priority), string(original.Status), nullableTimeString(original.DueAt), timeString(original.CreatedAt), timeString(original.UpdatedAt), nullableTimeString(original.CompletedAt), original.PendingAgent, joinSkills(original.Skills)); err != nil {
			_ = tx.Rollback()
			return err
		}
		for _, e := range original.TimeEntries {
			ended := e.EndedAt
			if ended == nil {
				ts := original.UpdatedAt
				if ts.Before(e.StartedAt) {
					ts = e.StartedAt
				}
				ended = &ts
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO time_entries(task_id, started_at, ended_at) VALUES (?,?,?)`, original.ID, timeString(e.StartedAt), timeString(*ended)); err != nil {
				_ = tx.Rollback()
				return err
			}
		}
	}
	if err := replaceRelations(ctx, tx, original.ID, tags, original.Subtasks); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.restoreAttachments(ctx, original)
}

func tagNames(tags []model.Tag) []string {
	out := make([]string, 0, len(tags))
	for _, tag := range tags {
		out = append(out, tag.Name)
	}
	return out
}

func Counters(ctx context.Context, s *Store) (Stats, error) {
	var st Stats
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(status <> 'done'),0), COALESCE(SUM(status='done'),0), COALESCE(SUM(status <> 'done' AND due_at IS NOT NULL AND date(due_at,'localtime')<date('now','localtime')),0), COALESCE(SUM(status <> 'done' AND due_at IS NOT NULL AND date(due_at,'localtime')=date('now','localtime')),0), COALESCE(SUM(status <> 'done' AND due_at IS NOT NULL AND date(due_at,'localtime')>date('now','localtime')),0), COALESCE(SUM(status = 'done' AND completed_at IS NOT NULL AND date(completed_at,'localtime')=date('now','localtime')),0) FROM tasks`).Scan(&st.Total, &st.Open, &st.Done, &st.Overdue, &st.DueToday, &st.Upcoming, &st.DoneToday)
	return st, err
}

type Stats struct {
	Total    int
	Open     int
	Done     int
	Overdue  int
	DueToday int
	Upcoming int
	// DoneToday counts tasks finished today, in local time.
	DoneToday int
}

func Seed(ctx context.Context, s *Store) error {
	work, err := s.ensureProject(ctx, "Work")
	if err != nil {
		return err
	}
	personal, err := s.ensureProject(ctx, "Personal")
	if err != nil {
		return err
	}
	side, err := s.ensureProject(ctx, "Side project")
	if err != nil {
		return err
	}
	for _, tag := range []struct{ name, color string }{
		{"urgent", "#F38BA8"},
		{"backend", "#7DD3C0"},
		{"errands", "#F5C26B"},
		{"reading", "#8AB4F8"},
	} {
		if _, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO tags(name, color) VALUES (?, ?)`, tag.name, tag.color); err != nil {
			return err
		}
	}

	now := time.Now()
	at := func(days, hour int) *time.Time {
		value := time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, now.Location()).AddDate(0, 0, days)
		return &value
	}
	overdue := at(-2, 15)
	today := at(0, 17)
	upcoming1 := at(4, 9)
	upcoming2 := at(5, 11)
	upcoming3 := at(7, 9)
	upcoming4 := at(9, 20)
	upcoming5 := at(13, 15)
	upcoming6 := at(15, 18)
	doneAt := at(-4, 18)

	samples := []struct {
		task model.Task
		tags []string
	}{
		{task: model.Task{ProjectID: work, Title: "Fix login token refresh bug", Priority: model.PriorityHigh, Status: model.StatusTodo, DueAt: overdue}, tags: []string{"backend"}},
		{task: model.Task{ProjectID: work, Title: "Write Q1 roadmap draft", Notes: "Outline the three big bets, owners and rough timelines. Share with the team before Monday standup.", Priority: model.PriorityMedium, Status: model.StatusInProgress, DueAt: today, Subtasks: []model.Subtask{
			{Title: "Collect last quarter's metrics", Done: true},
			{Title: "List candidate initiatives", Done: true},
			{Title: "Estimate effort per item"},
			{Title: "Send draft for review"},
		}}, tags: []string{"urgent"}},
		{task: model.Task{ProjectID: work, Title: "Review PR #482 — sqlite migrations", Priority: model.PriorityMedium, Status: model.StatusTodo, DueAt: today}, tags: []string{"backend"}},
		{task: model.Task{ProjectID: work, Title: "Reply to design feedback thread", Priority: model.PriorityLow, Status: model.StatusTodo, DueAt: today}},
		{task: model.Task{ProjectID: work, Title: "Set up CI for release builds", Priority: model.PriorityLow, Status: model.StatusTodo, DueAt: upcoming1}, tags: []string{"backend"}},
		{task: model.Task{ProjectID: work, Title: `Read "Designing Data-Intensive Apps" ch.3`, Priority: model.PriorityNone, Status: model.StatusTodo, DueAt: upcoming4}, tags: []string{"reading"}},
		{task: model.Task{ProjectID: work, Title: "Draft API schema for tasks table", Priority: model.PriorityMedium, Status: model.StatusDone, DueAt: doneAt, CompletedAt: doneAt}, tags: []string{"backend"}},
		{task: model.Task{ProjectID: personal, Title: "Renew library card", Priority: model.PriorityLow, Status: model.StatusTodo, DueAt: today}},
		{task: model.Task{ProjectID: personal, Title: "Book dentist", Priority: model.PriorityMedium, Status: model.StatusTodo, DueAt: upcoming2}, tags: []string{"errands"}},
		{task: model.Task{ProjectID: personal, Title: "Archive old tickets", Priority: model.PriorityNone, Status: model.StatusDone, CompletedAt: doneAt}},
		{task: model.Task{ProjectID: personal, Title: "Plan weekend hike", Priority: model.PriorityLow, Status: model.StatusTodo, DueAt: upcoming3}, tags: []string{"errands"}},
		{task: model.Task{ProjectID: personal, Title: `Read "The Design of Everyday Things"`, Priority: model.PriorityNone, Status: model.StatusTodo, DueAt: upcoming6}, tags: []string{"reading"}},
		{task: model.Task{ProjectID: personal, Title: "Buy groceries", Priority: model.PriorityNone, Status: model.StatusDone, CompletedAt: doneAt}, tags: []string{"errands"}},
		{task: model.Task{ProjectID: side, Title: "Sketch tickbox logo", Priority: model.PriorityNone, Status: model.StatusTodo, DueAt: upcoming5}},
	}
	for _, sample := range samples {
		task := sample.task
		if err := s.CreateTask(ctx, &task, sample.tags); err != nil {
			return err
		}
	}
	return nil
}

// Project management errors.
var (
	ErrProjectExists = errors.New("a project with that name already exists")
	ErrProjectName   = errors.New("project name can't be empty")
)

// MaxProjectName is the longest project name accepted.
const MaxProjectName = 40

func cleanProjectName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return "", ErrProjectName
	}
	if len([]rune(name)) > MaxProjectName {
		return "", fmt.Errorf("project name is longer than %d characters", MaxProjectName)
	}
	return name, nil
}

func (s *Store) projectNameTaken(ctx context.Context, name string, exceptID int64) (bool, error) {
	var count int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM projects WHERE name=? COLLATE NOCASE AND id<>?`, name, exceptID).Scan(&count)
	return count > 0, err
}

// CreateProject adds a project at the end of the project list.
func (s *Store) CreateProject(ctx context.Context, name string) (model.Project, error) {
	name, err := cleanProjectName(name)
	if err != nil {
		return model.Project{}, err
	}
	taken, err := s.projectNameTaken(ctx, name, 0)
	if err != nil {
		return model.Project{}, err
	}
	if taken {
		return model.Project{}, ErrProjectExists
	}
	if _, err := s.ensureProject(ctx, name); err != nil {
		return model.Project{}, err
	}
	return s.ProjectByName(ctx, name)
}

// RenameProject changes a project's name.
func (s *Store) RenameProject(ctx context.Context, id int64, name string) error {
	name, err := cleanProjectName(name)
	if err != nil {
		return err
	}
	taken, err := s.projectNameTaken(ctx, name, id)
	if err != nil {
		return err
	}
	if taken {
		return ErrProjectExists
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE projects SET name=? WHERE id=?`, name, id)
	return err
}

// DeleteProject removes a project together with its tasks, and returns
// how many tasks were deleted.
func (s *Store) DeleteProject(ctx context.Context, id int64) (int, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM tasks WHERE project_id=?`, id)
	if err != nil {
		return 0, err
	}
	var taskIDs []int64
	for rows.Next() {
		var taskID int64
		if err := rows.Scan(&taskID); err != nil {
			_ = rows.Close()
			return 0, err
		}
		taskIDs = append(taskIDs, taskID)
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM tasks WHERE project_id=?`, id)
	if err != nil {
		_ = tx.Rollback()
		return 0, err
	}
	deleted, _ := res.RowsAffected()
	if _, err := tx.ExecContext(ctx, `DELETE FROM projects WHERE id=?`, id); err != nil {
		_ = tx.Rollback()
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	for _, taskID := range taskIDs {
		s.markAttachmentsDeleted(taskID)
	}
	return int(deleted), nil
}

// Tag management errors.
var (
	ErrTagExists = errors.New("a tag with that name already exists")
	ErrTagName   = errors.New("tag name must be a single word")
)

func cleanTagName(name string) (string, error) {
	name = strings.TrimPrefix(strings.TrimSpace(name), "#")
	if name == "" || strings.ContainsAny(name, " \t#") {
		return "", ErrTagName
	}
	if len([]rune(name)) > MaxProjectName {
		return "", fmt.Errorf("tag name is longer than %d characters", MaxProjectName)
	}
	return name, nil
}

// RenameTag changes a tag's name on every task that uses it.
func (s *Store) RenameTag(ctx context.Context, id int64, name string) error {
	name, err := cleanTagName(name)
	if err != nil {
		return err
	}
	var count int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM tags WHERE name=? COLLATE NOCASE AND id<>?`, name, id).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return ErrTagExists
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE tags SET name=? WHERE id=?`, name, id)
	return err
}

// DeleteTag removes a tag and detaches it from all tasks. It returns how many
// tasks had the tag.
func (s *Store) DeleteTag(ctx context.Context, id int64) (int, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM task_tags WHERE tag_id=?`, id)
	if err != nil {
		_ = tx.Rollback()
		return 0, err
	}
	detached, _ := res.RowsAffected()
	if _, err := tx.ExecContext(ctx, `DELETE FROM tags WHERE id=?`, id); err != nil {
		_ = tx.Rollback()
		return 0, err
	}
	return int(detached), tx.Commit()
}

// DataVersion returns a number that changes whenever another connection,
// such as another tickbox process or the MCP server, commits a change to
// the database. Commits made through this store don't change it.
func (s *Store) DataVersion(ctx context.Context) (int64, error) {
	var version int64
	err := s.DB.QueryRowContext(ctx, `PRAGMA data_version`).Scan(&version)
	return version, err
}
