CREATE TABLE IF NOT EXISTS scheduled_job (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  kind TEXT NOT NULL,
  cron_expr TEXT NOT NULL,
  payload_json TEXT NOT NULL DEFAULT '{}',
  enabled INTEGER NOT NULL DEFAULT 1,
  last_run_at INTEGER,
  next_run_at INTEGER,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS job_run (
  id TEXT PRIMARY KEY,
  job_id TEXT NOT NULL REFERENCES scheduled_job(id) ON DELETE CASCADE,
  started_at INTEGER NOT NULL,
  completed_at INTEGER,
  status TEXT NOT NULL,
  log TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_job_run_job_started ON job_run(job_id, started_at DESC);
