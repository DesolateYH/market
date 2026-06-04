CREATE TABLE IF NOT EXISTS report_template (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  output_format TEXT NOT NULL,                 -- markdown | html | xlsx
  sections_json TEXT NOT NULL DEFAULT '[]',    -- ["portfolio_overview","ai_summary","performance","alerts"]
  portfolio_ids_json TEXT NOT NULL DEFAULT '[]',
  email_recipients_json TEXT NOT NULL DEFAULT '[]',
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS report_run (
  id TEXT PRIMARY KEY,
  template_id TEXT NOT NULL REFERENCES report_template(id) ON DELETE CASCADE,
  triggered_by TEXT NOT NULL,                  -- manual | scheduled
  status TEXT NOT NULL,                        -- running | completed | failed
  generated_at INTEGER NOT NULL,
  completed_at INTEGER,
  file_path TEXT NOT NULL DEFAULT '',
  output_format TEXT NOT NULL DEFAULT '',
  error_message TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_report_run_template_gen ON report_run(template_id, generated_at DESC);
CREATE INDEX IF NOT EXISTS idx_report_run_gen ON report_run(generated_at DESC);
