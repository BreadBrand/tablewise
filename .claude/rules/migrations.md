---
paths:
  - "backend/migrations/**"
---

- Every migration is a numbered pair: `NNNNNN_name.up.sql` and `NNNNNN_name.down.sql`, and the down file must fully undo the up file.
- Never edit a migration that has already been applied anywhere; add a new one.
- Update `docs/db-schema.md` in the same change.
- A migration that can fail on existing production data (a new unique index, a new constraint) must abort with a message naming the offending rows, and the check against production data happens before deploy.
- Take the next number from the highest file in the directory.
