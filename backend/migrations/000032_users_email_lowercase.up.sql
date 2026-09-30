-- Emails are compared exactly, so Foo@x.com and foo@x.com were separate
-- accounts. The application now lowercases on the way in; this makes the
-- database agree. If two existing accounts differ only by case, stop with a
-- message naming them instead of a bare unique-violation.
DO $$
DECLARE
    clash text;
BEGIN
    SELECT string_agg(k, ', ') INTO clash
    FROM (SELECT lower(email) AS k FROM users GROUP BY lower(email) HAVING count(*) > 1) d;
    IF clash IS NOT NULL THEN
        RAISE EXCEPTION 'cannot lowercase user emails: these differ only by case and must be merged or removed first: %', clash;
    END IF;
END $$;

UPDATE users SET email = lower(email) WHERE email <> lower(email);

ALTER TABLE users ADD CONSTRAINT users_email_lowercase CHECK (email = lower(email));
