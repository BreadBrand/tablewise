CREATE TABLE households (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE household_members (
  household_id uuid NOT NULL REFERENCES households(id) ON DELETE CASCADE,
  user_id uuid NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
  joined_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (household_id, user_id)
);

CREATE OR REPLACE FUNCTION create_solo_household_for_user() RETURNS trigger AS $$
DECLARE
  new_household_id uuid;
BEGIN
  INSERT INTO households DEFAULT VALUES RETURNING id INTO new_household_id;
  INSERT INTO household_members (household_id, user_id) VALUES (new_household_id, NEW.id);
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_create_solo_household
AFTER INSERT ON users
FOR EACH ROW EXECUTE FUNCTION create_solo_household_for_user();

-- Backfill: every user that already existed before this migration also
-- gets a solo household, since the trigger only fires on future inserts.
DO $$
DECLARE
  u RECORD;
  new_household_id uuid;
BEGIN
  FOR u IN SELECT id FROM users WHERE id NOT IN (SELECT user_id FROM household_members) LOOP
    INSERT INTO households DEFAULT VALUES RETURNING id INTO new_household_id;
    INSERT INTO household_members (household_id, user_id) VALUES (new_household_id, u.id);
  END LOOP;
END $$;
