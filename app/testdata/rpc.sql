-- Minimal procapi catalog. The test sets search_path to a fresh schema.
CREATE FUNCTION echo(a_name text DEFAULT 'default') RETURNS text
LANGUAGE sql STABLE AS $$ SELECT a_name $$;

CREATE FUNCTION echo_id(a_id bigint) RETURNS bigint
LANGUAGE sql STABLE AS $$ SELECT a_id $$;

CREATE FUNCTION echo_json(a_name jsonb) RETURNS jsonb
LANGUAGE sql STABLE AS $$ SELECT a_name $$;

CREATE TABLE saved (value text NOT NULL);
CREATE FUNCTION save(a_name text) RETURNS text
LANGUAGE sql VOLATILE SET search_path FROM CURRENT AS $$
    INSERT INTO saved VALUES (a_name) RETURNING value
$$;

-- Infinity cannot be encoded as JSON. The insert must roll back.
CREATE FUNCTION save_invalid(a_name text) RETURNS double precision
LANGUAGE sql VOLATILE SET search_path FROM CURRENT AS $$
    INSERT INTO saved VALUES (a_name) RETURNING 'Infinity'::double precision
$$;

-- Tests can pause this SELECT with an exclusive lock on saved.
CREATE FUNCTION wait_for(a_name text) RETURNS text
LANGUAGE sql STABLE SET search_path FROM CURRENT AS $$
    SELECT a_name FROM (SELECT count(*) FROM saved) AS rows
$$;

CREATE FUNCTION index(text[]) RETURNS TABLE (
    code text, nspname text, proname text, anno text, is_ro bool,
    is_set bool, is_struct bool, sample text, result text
) LANGUAGE sql STABLE SET search_path FROM CURRENT AS $$
    SELECT method, current_schema()::text, method, NULL::text, read_only,
           false, false, NULL::text, result_type
    FROM (VALUES
        ('echo', 'text', true),
        ('echo_id', 'bigint', true),
        ('echo_json', 'jsonb', true),
        ('wait_for', 'text', true),
        ('save', 'text', false),
        ('save_invalid', 'double precision', false)
    ) methods(method, result_type, read_only)
$$;

CREATE FUNCTION func_args(text) RETURNS TABLE (
    arg text, type text, required bool, def_val text, anno text
) LANGUAGE sql STABLE AS $$
    SELECT CASE WHEN $1 = 'echo_id' THEN 'a_id' ELSE 'a_name' END,
           CASE $1 WHEN 'echo_id' THEN 'bigint' WHEN 'echo_json' THEN 'jsonb' ELSE 'text' END,
           $1 <> 'echo', NULL::text, NULL::text
$$;

CREATE FUNCTION func_result(text) RETURNS TABLE (arg text, type text, anno text)
LANGUAGE sql STABLE AS $$ SELECT NULL::text, NULL::text, NULL::text WHERE false $$;
