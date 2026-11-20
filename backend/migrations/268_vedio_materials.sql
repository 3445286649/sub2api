CREATE TABLE vedio_materials (
    id TEXT PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    api_key_id BIGINT NOT NULL,
    group_id BIGINT NOT NULL,
    kind TEXT NOT NULL,
    size_bytes BIGINT NOT NULL CHECK (size_bytes > 0 AND size_bytes <= 52428800),
    duration_seconds DOUBLE PRECISION NOT NULL DEFAULT 0,
    object_key TEXT NOT NULL,
    url TEXT NOT NULL DEFAULT '',
    state TEXT NOT NULL DEFAULT 'uploading',
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX vedio_materials_owner_idx ON vedio_materials(user_id, created_at);
CREATE INDEX vedio_materials_expiry_idx ON vedio_materials(expires_at) WHERE state <> 'deleted';
