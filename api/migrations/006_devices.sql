-- The phone apps (mobile/): where to push. A phone's push token (APNs on iOS, FCM on Android)
-- belongs to whoever signed in on it last. Someone with a phone here gets Cotinha's pushes from
-- the Cotinha app, not through the Games Night app (pushes.go).
CREATE TABLE devices (
    token       text PRIMARY KEY CHECK (char_length(token) BETWEEN 8 AND 400),
    user_id     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    platform    text NOT NULL CHECK (platform IN ('ios', 'android')),
    app         text NOT NULL CHECK (char_length(app) BETWEEN 3 AND 120), -- the bundle id: APNs's topic
    sandbox     boolean NOT NULL DEFAULT false,                           -- APNs's development host (debug builds)
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX devices_user_idx ON devices(user_id);
