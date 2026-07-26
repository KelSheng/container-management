CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE TABLE users (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email             VARCHAR(255) NOT NULL UNIQUE,
    password_hash     VARCHAR(255),
    display_name      VARCHAR(255) NOT NULL DEFAULT '',
    oauth_provider    VARCHAR(32),
    oauth_subject_id  VARCHAR(255),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_users_oauth UNIQUE (oauth_provider, oauth_subject_id)
);

CREATE TABLE files (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id            UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    original_filename  VARCHAR(512) NOT NULL,
    stored_path        VARCHAR(1024) NOT NULL,
    content_type       VARCHAR(255) NOT NULL DEFAULT '',
    size_bytes         BIGINT NOT NULL DEFAULT 0,
    checksum           VARCHAR(128) NOT NULL DEFAULT '',
    status             VARCHAR(32) NOT NULL DEFAULT 'uploading',
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_files_user_id ON files(user_id);

CREATE TABLE containers (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id              UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name                 VARCHAR(255) NOT NULL,
    runtime_type         VARCHAR(16) NOT NULL CHECK (runtime_type IN ('docker', 'k8s')),
    external_ref         VARCHAR(255),
    image                VARCHAR(512) NOT NULL,
    status               VARCHAR(32) NOT NULL DEFAULT 'creating',
    cpu_limit            VARCHAR(32) NOT NULL DEFAULT '',
    memory_limit         VARCHAR(32) NOT NULL DEFAULT '',
    mounted_volume_path  VARCHAR(1024) NOT NULL DEFAULT '',
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_containers_user_id ON containers(user_id);
CREATE UNIQUE INDEX uq_containers_runtime_ref ON containers(runtime_type, external_ref) WHERE external_ref IS NOT NULL;

CREATE TABLE container_events (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    container_id  UUID NOT NULL REFERENCES containers(id) ON DELETE CASCADE,
    action        VARCHAR(32) NOT NULL,
    status        VARCHAR(16) NOT NULL,
    message       TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_container_events_container_id ON container_events(container_id);
