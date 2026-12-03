SET LOCAL lock_timeout = '5s';

-- Convert legacy support_tickets/support_ticket_messages in place if present.
-- A fresh or already-migrated target database has no legacy title column.
DO $$
BEGIN
    IF to_regclass(format('%I.support_tickets', current_schema())) IS NULL OR NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema() AND table_name = 'support_tickets' AND column_name = 'title'
    ) OR EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema() AND table_name = 'support_tickets' AND column_name = 'subject'
    ) THEN
        RETURN;
    END IF;

    ALTER TABLE support_tickets
        ADD COLUMN subject TEXT,
        ADD COLUMN contact TEXT NOT NULL DEFAULT '',
        ADD COLUMN assignee_id BIGINT REFERENCES users(id),
        ADD COLUMN client_id UUID,
        ADD COLUMN creation_day DATE,
        ADD COLUMN request_hash TEXT NOT NULL DEFAULT '',
        ADD COLUMN user_read_id BIGINT NOT NULL DEFAULT 0,
        ADD COLUMN admin_read_id BIGINT NOT NULL DEFAULT 0,
        ADD COLUMN last_message_id BIGINT NOT NULL DEFAULT 0,
        ADD COLUMN last_message_preview TEXT NOT NULL DEFAULT '',
        ADD COLUMN legacy_category TEXT,
        ADD COLUMN legacy_status TEXT,
        ADD COLUMN legacy_priority TEXT;

    ALTER TABLE support_ticket_messages
        ADD COLUMN author_id BIGINT REFERENCES users(id),
        ADD COLUMN author_role TEXT,
        ADD COLUMN kind TEXT NOT NULL DEFAULT 'reply',
        ADD COLUMN event_type TEXT NOT NULL DEFAULT '',
        ADD COLUMN event_data JSONB NOT NULL DEFAULT '{}',
        ADD COLUMN client_id UUID,
        ADD COLUMN request_hash TEXT NOT NULL DEFAULT '';

    UPDATE support_ticket_messages
    SET author_id = sender_id,
        author_role = sender_role;

    UPDATE support_tickets t
    SET subject = t.title,
        assignee_id = t.assigned_admin_id,
        creation_day = (t.created_at AT TIME ZONE 'Asia/Shanghai')::date,
        legacy_category = t.category,
        legacy_status = t.status,
        legacy_priority = t.priority,
        category = CASE t.category
            WHEN 'recharge' THEN 'billing'
            WHEN 'subscription' THEN 'billing'
            WHEN 'api_issue' THEN 'api'
            WHEN 'account' THEN 'account'
            ELSE 'other'
        END,
        status = CASE t.status
            WHEN 'pending_user' THEN 'waiting_user'
            WHEN 'pending_admin' THEN 'open'
            WHEN 'closed' THEN 'closed'
            ELSE 'open'
        END,
        priority = CASE WHEN t.priority IN ('normal', 'high', 'urgent') THEN t.priority ELSE 'normal' END,
        last_message_at = COALESCE(t.last_message_at, t.created_at),
        last_message_id = COALESCE((SELECT MAX(m.id) FROM support_ticket_messages m WHERE m.ticket_id = t.id), 0),
        last_message_preview = COALESCE((
            SELECT left(m.content, 200) FROM support_ticket_messages m
            WHERE m.ticket_id = t.id ORDER BY m.id DESC LIMIT 1
        ), ''),
        user_read_id = COALESCE((
            SELECT MAX(m.id) FROM support_ticket_messages m
            WHERE m.ticket_id = t.id AND m.created_at <= t.user_last_read_at
        ), 0),
        admin_read_id = COALESCE((
            SELECT MAX(m.id) FROM support_ticket_messages m
            WHERE m.ticket_id = t.id AND m.created_at <= t.admin_last_read_at
        ), 0);

    -- Keep one ticket per historical user/day in the daily-creation index.
    -- Additional tickets retain their original created_at and remain visible.
    WITH ranked AS (
        SELECT id, ROW_NUMBER() OVER (
            PARTITION BY user_id, creation_day ORDER BY created_at DESC, id DESC
        ) AS position
        FROM support_tickets
    )
    UPDATE support_tickets t SET creation_day = NULL
    FROM ranked WHERE ranked.id = t.id AND ranked.position > 1;

    ALTER TABLE support_tickets
        ALTER COLUMN title DROP NOT NULL,
        ALTER COLUMN subject SET NOT NULL,
        ALTER COLUMN creation_day SET DEFAULT ((clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date),
        ALTER COLUMN category SET DEFAULT 'other',
        ALTER COLUMN status SET DEFAULT 'open',
        ALTER COLUMN last_message_at SET NOT NULL,
        ALTER COLUMN last_message_at SET DEFAULT clock_timestamp(),
        ADD CONSTRAINT support_tickets_creation_day_required CHECK (client_id IS NULL OR creation_day IS NOT NULL);
    ALTER TABLE support_ticket_messages
        ALTER COLUMN sender_id DROP NOT NULL,
        ALTER COLUMN sender_role DROP NOT NULL,
        ALTER COLUMN author_role SET NOT NULL;

    CREATE UNIQUE INDEX support_tickets_user_day_unique
        ON support_tickets (user_id, creation_day);
    CREATE UNIQUE INDEX support_tickets_user_client_unique
        ON support_tickets (user_id, client_id) WHERE client_id IS NOT NULL;
END $$;

CREATE TABLE IF NOT EXISTS support_tickets (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    subject TEXT NOT NULL CHECK (char_length(subject) BETWEEN 1 AND 160),
    contact TEXT NOT NULL DEFAULT '' CHECK (char_length(contact) <= 200),
    category TEXT NOT NULL CHECK (category IN ('billing', 'api', 'account', 'other')),
    priority TEXT NOT NULL CHECK (priority IN ('normal', 'high', 'urgent')),
    status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'in_progress', 'waiting_user', 'resolved', 'closed')),
    assignee_id BIGINT REFERENCES users(id),
    client_id UUID NOT NULL,
    creation_day DATE NOT NULL DEFAULT ((clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date),
    request_hash TEXT NOT NULL,
    user_read_id BIGINT NOT NULL DEFAULT 0,
    admin_read_id BIGINT NOT NULL DEFAULT 0,
    last_message_id BIGINT NOT NULL DEFAULT 0,
    last_message_preview TEXT NOT NULL DEFAULT '',
    last_message_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (user_id, client_id),
    CONSTRAINT support_tickets_user_day_unique UNIQUE (user_id, creation_day)
);

CREATE TABLE IF NOT EXISTS support_ticket_messages (
    id BIGSERIAL PRIMARY KEY,
    ticket_id BIGINT NOT NULL REFERENCES support_tickets(id) ON DELETE CASCADE,
    author_id BIGINT REFERENCES users(id),
    author_role TEXT NOT NULL CHECK (author_role IN ('user', 'admin', 'system')),
    content TEXT NOT NULL CHECK (char_length(content) BETWEEN 1 AND 10000),
    kind TEXT NOT NULL CHECK (kind IN ('reply', 'event')),
    event_type TEXT NOT NULL DEFAULT '',
    event_data JSONB NOT NULL DEFAULT '{}',
    client_id UUID,
    request_hash TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    CHECK (jsonb_typeof(event_data) = 'object')
);

-- Serialize creation without locking billing/user rows; retries check client_id first.
CREATE TABLE IF NOT EXISTS support_ticket_user_locks (
    user_id BIGINT PRIMARY KEY REFERENCES users(id)
);

CREATE TABLE IF NOT EXISTS support_ticket_rate_limits (
    user_id BIGINT NOT NULL REFERENCES users(id),
    action TEXT NOT NULL CHECK (action IN ('create', 'write')),
    window_start TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    count INTEGER NOT NULL DEFAULT 1,
    PRIMARY KEY (user_id, action)
);

-- Delivery watermarks are distinct from read cursors. GET never marks messages read.
CREATE TABLE IF NOT EXISTS support_ticket_views (
    ticket_id BIGINT NOT NULL REFERENCES support_tickets(id) ON DELETE CASCADE,
    viewer_id BIGINT NOT NULL REFERENCES users(id),
    admin_view BOOLEAN NOT NULL,
    last_seen_id BIGINT NOT NULL,
    PRIMARY KEY (ticket_id, viewer_id, admin_view)
);

CREATE INDEX IF NOT EXISTS support_tickets_user_updated_idx ON support_tickets (user_id, updated_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS support_tickets_updated_idx ON support_tickets (updated_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS support_tickets_status_updated_idx ON support_tickets (status, updated_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS support_tickets_assignee_updated_idx ON support_tickets (assignee_id, updated_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS support_ticket_messages_page_idx ON support_ticket_messages (ticket_id, id DESC);
CREATE INDEX IF NOT EXISTS support_ticket_messages_unread_idx ON support_ticket_messages (ticket_id, author_role, id) WHERE kind = 'reply';
CREATE UNIQUE INDEX IF NOT EXISTS support_ticket_messages_client_idx ON support_ticket_messages (ticket_id, author_id, author_role, client_id) WHERE client_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS support_ticket_attachments (
    id BIGSERIAL PRIMARY KEY,
    ticket_id BIGINT REFERENCES support_tickets(id) ON DELETE CASCADE,
    message_id BIGINT REFERENCES support_ticket_messages(id) ON DELETE CASCADE,
    uploader_id BIGINT NOT NULL REFERENCES users(id),
    file_name TEXT NOT NULL DEFAULT '' CHECK (char_length(file_name) <= 255),
    content_type TEXT NOT NULL CHECK (content_type IN ('image/png', 'image/jpeg', 'image/webp', 'image/gif')),
    size_bytes INTEGER NOT NULL CHECK (size_bytes BETWEEN 1 AND 5242880),
    width INTEGER NOT NULL CHECK (width BETWEEN 1 AND 8192),
    height INTEGER NOT NULL CHECK (height BETWEEN 1 AND 8192),
    sha256 TEXT NOT NULL CHECK (char_length(sha256) = 64),
    data BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    CHECK ((ticket_id IS NULL AND message_id IS NULL) OR (ticket_id IS NOT NULL AND message_id IS NOT NULL))
);

CREATE INDEX IF NOT EXISTS support_ticket_attachments_message_idx
    ON support_ticket_attachments (message_id, id)
    WHERE message_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS support_ticket_attachments_ticket_idx
    ON support_ticket_attachments (ticket_id, id)
    WHERE ticket_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS support_ticket_attachments_orphan_idx
    ON support_ticket_attachments (created_at)
    WHERE message_id IS NULL;

CREATE INDEX IF NOT EXISTS support_ticket_attachments_uploader_orphan_idx
    ON support_ticket_attachments (uploader_id, created_at)
    WHERE message_id IS NULL;
