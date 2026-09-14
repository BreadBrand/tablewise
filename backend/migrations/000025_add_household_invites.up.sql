CREATE TABLE household_invites (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  household_id uuid NOT NULL REFERENCES households(id) ON DELETE CASCADE,
  inviting_user_id uuid NOT NULL REFERENCES users(id),
  invited_user_id uuid NOT NULL REFERENCES users(id),
  status text NOT NULL CHECK (status IN ('pending', 'accepted', 'declined', 'canceled')),
  created_at timestamptz NOT NULL DEFAULT now(),
  responded_at timestamptz
);

CREATE INDEX idx_household_invites_invited_user ON household_invites(invited_user_id) WHERE status = 'pending';
CREATE INDEX idx_household_invites_inviting_user ON household_invites(inviting_user_id) WHERE status = 'pending';
