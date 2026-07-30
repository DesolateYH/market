-- A rule that trips at 03:00 used to send its email at 03:00. quiet_from /
-- quiet_to bound an optional "HH:MM" window, in market time, during which the
-- rule still records its event and in-app notification but sends nothing
-- outward. Empty strings (the default) mean no quiet window, so existing rules
-- keep behaving exactly as before.
ALTER TABLE alert_rule ADD COLUMN quiet_from TEXT NOT NULL DEFAULT '';
ALTER TABLE alert_rule ADD COLUMN quiet_to TEXT NOT NULL DEFAULT '';
