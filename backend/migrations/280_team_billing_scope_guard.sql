-- Fail closed for old workers, which can still pick up new asynchronous jobs.
-- Transaction-local scope cannot leak through pooled connections.
CREATE OR REPLACE FUNCTION enforce_team_billing_scope() RETURNS TRIGGER AS $$
DECLARE team BIGINT; owner_id BIGINT; scope TEXT;
BEGIN
 SELECT team_id,user_id INTO team,owner_id FROM api_keys WHERE id=NEW.api_key_id;
 scope := COALESCE(current_setting('sub2api.team_billing_scope',true),'');
 IF team IS NOT NULL THEN
  IF scope <> team::text || ':' || owner_id::text THEN
   RAISE EXCEPTION 'team billing requires matching funding scope' USING ERRCODE='23514';
  END IF;
 ELSIF scope <> '' THEN
  RAISE EXCEPTION 'personal key cannot use team funding scope' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END;
$$ LANGUAGE plpgsql;
CREATE TRIGGER trg_billing_team_scope BEFORE INSERT ON usage_billing_dedup
 FOR EACH ROW EXECUTE FUNCTION enforce_team_billing_scope();
