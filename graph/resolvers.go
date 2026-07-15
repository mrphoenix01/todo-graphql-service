package graph

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

type User struct {
	ID    int64
	Email string
	Name  string
}

type Task struct {
	ID          int64
	UserID      int64
	Title       string
	Description sql.NullString
	Status      string
	DueDate     sql.NullTime
}

type resolver struct {
	db *sql.DB
}

type scanner interface {
	Scan(dest ...any) error
}

func parseID(value any) (int64, error) {
	id, err := strconv.ParseInt(fmt.Sprint(value), 10, 64)
	if err != nil || id < 1 {
		return 0, fmt.Errorf("invalid ID %q", value)
	}
	return id, nil
}

func scanUser(row scanner) (*User, error) {
	var user User
	if err := row.Scan(&user.ID, &user.Email, &user.Name); err != nil {
		return nil, err
	}
	return &user, nil
}

func scanTask(row scanner) (*Task, error) {
	var task Task
	if err := row.Scan(
		&task.ID,
		&task.UserID,
		&task.Title,
		&task.Description,
		&task.Status,
		&task.DueDate,
	); err != nil {
		return nil, err
	}
	return &task, nil
}

func (r *resolver) user(ctx context.Context, id int64) (*User, error) {
	user, err := scanUser(r.db.QueryRowContext(ctx,
		`SELECT id, email, name FROM users WHERE id = $1`, id,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query user %d: %w", id, err)
	}
	return user, nil
}

func (r *resolver) users(ctx context.Context) ([]*User, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, email, name FROM users ORDER BY id`,
	)
	if err != nil {
		return nil, fmt.Errorf("query users: %w", err)
	}
	defer rows.Close()

	users := make([]*User, 0)
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate users: %w", err)
	}
	return users, nil
}

func (r *resolver) taskCount(ctx context.Context, userID int64) (int, error) {
	var count int
	if err := r.db.QueryRowContext(ctx,
		`SELECT count(*) FROM tasks WHERE user_id = $1`, userID,
	).Scan(&count); err != nil {
		return 0, fmt.Errorf("count tasks for user %d: %w", userID, err)
	}
	return count, nil
}

func (r *resolver) task(ctx context.Context, id int64) (*Task, error) {
	task, err := scanTask(r.db.QueryRowContext(ctx,
		`SELECT id, user_id, title, description, status, due_date
		 FROM tasks
		 WHERE id = $1`, id,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query task %d: %w", id, err)
	}
	return task, nil
}

func (r *resolver) tasks(ctx context.Context, status *string, userID *int64) ([]*Task, error) {
	query := `SELECT id, user_id, title, description, status, due_date FROM tasks`
	conditions := make([]string, 0, 2)
	args := make([]any, 0, 2)

	if status != nil {
		args = append(args, *status)
		conditions = append(conditions, fmt.Sprintf("status = $%d", len(args)))
	}
	if userID != nil {
		args = append(args, *userID)
		conditions = append(conditions, fmt.Sprintf("user_id = $%d", len(args)))
	}
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	query += " ORDER BY id"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query tasks: %w", err)
	}
	defer rows.Close()

	tasks := make([]*Task, 0)
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, fmt.Errorf("scan task: %w", err)
		}
		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tasks: %w", err)
	}
	return tasks, nil
}

func (r *resolver) tags(ctx context.Context, taskID int64) ([]string, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT tag FROM task_tags WHERE task_id = $1 ORDER BY tag`, taskID,
	)
	if err != nil {
		return nil, fmt.Errorf("query tags for task %d: %w", taskID, err)
	}
	defer rows.Close()

	tags := make([]string, 0)
	for rows.Next() {
		var tag string
		if err := rows.Scan(&tag); err != nil {
			return nil, fmt.Errorf("scan tag for task %d: %w", taskID, err)
		}
		tags = append(tags, tag)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tags for task %d: %w", taskID, err)
	}
	return tags, nil
}

func (r *resolver) createTask(
	ctx context.Context,
	userID int64,
	title string,
	description *string,
	dueDate *time.Time,
	tags []string,
) (*Task, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, errors.New("title must not be empty")
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create task transaction: %w", err)
	}
	defer tx.Rollback()

	var userExists bool
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM users WHERE id = $1)`, userID,
	).Scan(&userExists); err != nil {
		return nil, fmt.Errorf("check user %d: %w", userID, err)
	}
	if !userExists {
		return nil, fmt.Errorf("user %d not found", userID)
	}

	var descriptionValue any
	if description != nil {
		descriptionValue = *description
	}
	var dueDateValue any
	if dueDate != nil {
		dueDateValue = *dueDate
	}

	task, err := scanTask(tx.QueryRowContext(ctx,
		`INSERT INTO tasks (user_id, title, description, due_date)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id, user_id, title, description, status, due_date`,
		userID, title, descriptionValue, dueDateValue,
	))
	if err != nil {
		return nil, fmt.Errorf("insert task: %w", err)
	}

	for _, tag := range uniqueTags(tags) {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO task_tags (task_id, tag) VALUES ($1, $2)`,
			task.ID, tag,
		); err != nil {
			return nil, fmt.Errorf("insert tag %q: %w", tag, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit create task transaction: %w", err)
	}
	return task, nil
}

func (r *resolver) updateTaskStatus(ctx context.Context, id int64, status string) (*Task, error) {
	task, err := scanTask(r.db.QueryRowContext(ctx,
		`UPDATE tasks
		 SET status = $2, updated_at = now()
		 WHERE id = $1
		 RETURNING id, user_id, title, description, status, due_date`,
		id, status,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("task %d not found", id)
	}
	if err != nil {
		return nil, fmt.Errorf("update task %d status: %w", id, err)
	}
	return task, nil
}

func uniqueTags(tags []string) []string {
	seen := make(map[string]struct{}, len(tags))
	result := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}
		if _, exists := seen[tag]; exists {
			continue
		}
		seen[tag] = struct{}{}
		result = append(result, tag)
	}
	sort.Strings(result)
	return result
}
