SET LOCAL lock_timeout = '5s';
ALTER TABLE api_keys ALTER COLUMN key TYPE VARCHAR(256);
-- Team credentials are never stored verbatim. Stored values exceed the old
-- gateway's 128-byte credential limit, so old binaries cannot authenticate them.
ALTER TABLE api_keys ADD CONSTRAINT ck_team_key_storage
 CHECK (team_id IS NULL OR (length(key)>128 AND key LIKE 'team-key-sha256:%'));
CREATE OR REPLACE FUNCTION enforce_team_key_create() RETURNS TRIGGER AS $$
DECLARE t teams%ROWTYPE; m team_members%ROWTYPE; n BIGINT;
BEGIN
 IF TG_OP = 'UPDATE' THEN
  IF OLD.team_id IS DISTINCT FROM NEW.team_id OR (OLD.team_id IS NOT NULL AND OLD.user_id <> NEW.user_id) THEN
   RAISE EXCEPTION 'API key funding scope is immutable' USING ERRCODE='23514';
  END IF;
  RETURN NEW;
 END IF;
 IF NEW.team_id IS NULL THEN RETURN NEW; END IF;
 SELECT * INTO t FROM teams WHERE id=NEW.team_id AND deleted_at IS NULL FOR UPDATE;
 IF NOT FOUND OR t.status <> 'active' THEN RAISE EXCEPTION 'team unavailable'; END IF;
 SELECT * INTO m FROM team_members WHERE team_id=t.id AND user_id=NEW.user_id AND deleted_at IS NULL FOR UPDATE;
 IF NOT FOUND OR m.status <> 'active' OR (m.role='member' AND NOT t.allow_member_key_creation) THEN RAISE EXCEPTION 'team key creation forbidden'; END IF;
 IF NOT EXISTS (SELECT 1 FROM groups WHERE id=NEW.group_id AND subscription_type='standard' AND deleted_at IS NULL) THEN
  RAISE EXCEPTION 'team keys require a standard group';
 END IF;
 SELECT COUNT(*) INTO n FROM api_keys WHERE team_id=t.id AND deleted_at IS NULL;
 IF n>=t.max_api_keys THEN RAISE EXCEPTION 'team key limit reached'; END IF;
 RETURN NEW;
END;
$$ LANGUAGE plpgsql;
CREATE TRIGGER trg_team_key_scope BEFORE INSERT OR UPDATE ON api_keys FOR EACH ROW EXECUTE FUNCTION enforce_team_key_create();
CREATE OR REPLACE FUNCTION attribute_team_usage() RETURNS TRIGGER AS $$
BEGIN
 SELECT team_id INTO NEW.team_id FROM api_keys WHERE id=NEW.api_key_id;
 RETURN NEW;
END;
$$ LANGUAGE plpgsql;
CREATE TRIGGER trg_usage_team_scope BEFORE INSERT ON usage_logs FOR EACH ROW EXECUTE FUNCTION attribute_team_usage();
