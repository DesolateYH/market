-- 026_notification_delivery_error.sql
-- An outbound channel that failed was discarded with `_ = ch.Send(...)` — not even a
-- log line. Someone who set up SMTP so a stop-loss would reach them by email could go
-- a month without learning that nothing had been delivered, because the in-app copy
-- always succeeds and looks identical either way.
--
-- The note goes on the notification rather than into a separate log, because the
-- notification is where the reader already is: the row that says 回撤超过 10% is
-- exactly where "and the email did not go out" belongs.
--
-- Empty means every requested channel was accepted, which is also what every existing
-- row gets. That is the right default: those rows were dispatched before anyone was
-- checking, so claiming a failure would be as wrong as claiming success — but an
-- unsent email is a rarer event than a sent one, and the in-app copy is the record
-- that always exists.

ALTER TABLE notification ADD COLUMN delivery_error TEXT NOT NULL DEFAULT '';
