-- People log in at the account service (accounts.nelsul.com). Each local user row now
-- belongs to an account and keeps a copy of its name, @ and photo (avatar_url); the Pix key
-- stays here. Login codes, sessions, friendships, friend requests, request blocks and the
-- photo key moved to the account service (its "accounts merge" copied them on 2026-11-30),
-- so they go away here.
ALTER TABLE users ADD COLUMN account_id uuid UNIQUE;
ALTER TABLE users ADD COLUMN avatar_url text NOT NULL DEFAULT '';
ALTER TABLE users DROP COLUMN avatar_key;
DROP TABLE request_blocks;
DROP TABLE friend_requests;
DROP TABLE friendships;
DROP TABLE sessions;
DROP TABLE login_codes;
