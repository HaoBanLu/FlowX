# FlowX Repository Instructions

## Source of truth

- Start with `README.md` and the relevant files in `docs/` before changing behavior.
- `TODO.md` is the only progress tracker. Update the relevant current-release checklist and mark completion only after code, tests, and related docs pass.
- Do not add features outside the MVP without explicit user approval.

## Repository boundaries

- Put Go services, backend shared packages, migrations, and generated contracts under `backend/`.
- Put browser applications under `frontend/` and deployment assets under `deploy/`.
- Do not create empty future directories. Create a directory only when its first real file is needed.
- Keep `control-api`, `traffic-gateway`, and `event-worker` independently buildable; services must not import another service's `internal` packages.
- Preserve real IP and user relationships. Never fabricate IP, device, UV, click, source, or conversion data.

## Shared conventions

- Use Simplified Chinese for user-facing discussion, product documents, admin UI text, and runbooks.
- Use English for code identifiers, packages, database objects, API fields, configuration keys, logs, metrics, and commit messages.
- Use UTC internally, exact decimal types for money, UUID internal IDs, and non-enumerable public short codes.
- Never commit or log secrets, raw credentials, full sensitive URLs, or unmasked sensitive data.
- Prefer the existing documented stack. A new production dependency requires a documented reason.

## Workflow

1. Select the relevant current-release task and mark it `DOING`.
2. Inspect the affected design, service boundary, and data contract.
3. Implement the smallest complete vertical change.
4. Add tests proportional to risk and run the focused quality gates.
5. Update documentation and `TODO.md` in the same change.

Cursor-specific scoped rules live in `.cursor/rules/`. Codex uses this root file and, once code directories exist, may use closer `AGENTS.md` files for module-specific overrides.
