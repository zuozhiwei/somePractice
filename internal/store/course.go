package store

import "database/sql"

// CourseSchema is shared by server startup and the transactional curriculum publisher.
const CourseSchema = `
	CREATE TABLE IF NOT EXISTS course_editions (
		edition TEXT PRIMARY KEY, checksum TEXT NOT NULL, applied_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
	CREATE TABLE IF NOT EXISTS course_archive_maps (
		map_id INTEGER PRIMARY KEY REFERENCES maps(id) ON DELETE CASCADE
	);
	CREATE TABLE IF NOT EXISTS course_archive_levels (
		level_id INTEGER PRIMARY KEY REFERENCES levels(id) ON DELETE CASCADE
	);
	CREATE TABLE IF NOT EXISTS course_archive_tasks (
		task_id INTEGER PRIMARY KEY REFERENCES tasks(id) ON DELETE CASCADE
	);
	CREATE TABLE IF NOT EXISTS course_tasks (
		task_id INTEGER PRIMARY KEY REFERENCES tasks(id) ON DELETE RESTRICT,
		edition TEXT NOT NULL,
		number INTEGER NOT NULL CHECK(number BETWEEN 1 AND 40),
		spec TEXT NOT NULL CHECK(json_valid(spec)),
		reviewer_guide TEXT NOT NULL,
		UNIQUE(edition,number)
	);
	CREATE TABLE IF NOT EXISTS course_task_content (
		task_id INTEGER PRIMARY KEY REFERENCES course_tasks(task_id) ON DELETE CASCADE,
		submission_requirements TEXT NOT NULL,
		video_url TEXT NOT NULL DEFAULT ''
	);
	CREATE TABLE IF NOT EXISTS course_attempts (
		id TEXT PRIMARY KEY,
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		task_id INTEGER NOT NULL REFERENCES course_tasks(task_id),
		submission_id INTEGER UNIQUE REFERENCES user_task_submissions(id) ON DELETE CASCADE,
		artifact_name TEXT NOT NULL, artifact_hash TEXT NOT NULL, bytes INTEGER NOT NULL CHECK(bytes>=0),
		delivery TEXT NOT NULL CHECK(json_valid(delivery)),
		state TEXT NOT NULL CHECK(state IN ('QUEUED','RUNNING','READY')),
		report TEXT CHECK(report IS NULL OR json_valid(report)),
		created INTEGER NOT NULL, expires INTEGER NOT NULL,
		lease TEXT
	);
	CREATE INDEX IF NOT EXISTS course_attempts_owner ON course_attempts(user_id,task_id,created DESC);
	CREATE INDEX IF NOT EXISTS course_attempts_queue ON course_attempts(state,created,id) WHERE submission_id IS NULL;
`

func ensureCourse(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(CourseSchema); err != nil {
		return err
	}
	return tx.Commit()
}
