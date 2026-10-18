---
paths:
  - "backend/internal/httpapi/**"
  - "backend/internal/*/handler.go"
  - "frontend/src/lib/api.ts"
---

- A route, request shape, response shape or status code change updates `docs/api-contract.md` in the same change, and `docs/api-map.html` when routes are added or removed.
- Every authenticated handler reads the caller id through the helper that answers 401 when it is missing.
- Queries scope by the caller's household, resolved on the server from the caller id and not taken from the request.
- Internal errors are logged and answered with a generic 500 through `auth.WriteInternalError`.
- The client in `frontend/src/lib/api.ts` and its test change together with the contract.
