-- Pushes through the Games Night app (gamesnight.go): each new notification goes out once, and
-- pushed_at says when. The ones from before count as sent, so the first deploy pushes nothing old.
ALTER TABLE notifications ADD COLUMN pushed_at timestamptz;
UPDATE notifications SET pushed_at = created_at;
CREATE INDEX notifications_unpushed_idx ON notifications(created_at) WHERE pushed_at IS NULL;
