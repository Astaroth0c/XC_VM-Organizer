# Panel distribution: implementation contract

Status: design grounded in repository inspection; no production endpoint is assumed to exist until implemented and tested.

## Product rule

XC_VM Organizer is the source of truth for preparation. It imports internet playlists, normalizes entries, validates stream URLs, deduplicates, maps categories and EPG identifiers, then publishes a reviewed snapshot to one or more independent destinations.

A panel must never fetch an untrusted internet playlist and parse it itself as part of this workflow. The Organizer sends normalized records over an authenticated HTTPS connection.

## Shared publication model

Each publication has:
- immutable publication ID and playlist ID;
- destination connection ID;
- SHA-256 manifest hash;
- stable source IDs for each normalized stream;
- explicit dry-run / confirmed state;
- per-item result and a resumable audit record.

Stable identity must be derived from the Organizer's persisted stream identity, not the stream URL alone: URLs can rotate while a channel remains the same. Name/category matching is only a suggested match and must be reviewed when ambiguous.

A destination adapter must implement:
1. connection test (read-only);
2. capability discovery;
3. catalog read;
4. preview (read-only, returns create/update/unchanged/conflict counts);
5. publish (requires explicit confirmation);
6. publication status/reconciliation.

Never delete destination records as a side effect of publishing a playlist. Deletion, replace, stream start/stop, line creation/renewal and customer changes are separate privileged workflows, disabled by default.

## OrangeXCVM: observed API and required adapter

Inspected:
- `src/Public/Controllers/Api/AdminApiController.php`
- `src/Public/Controllers/Api/AdminAPIWrapper.php`

The administrative API accepts an `action` and `api_key`; it has actions including `get_streams`, `get_categories`, `create_category`, `create_stream`, `edit_stream`, and `delete_stream`. The API checks both token action scope and the registered user's panel permissions. Non-read actions are written to the administrative audit trail.

The existing `create_stream` calls `StreamService::process($data)`; `edit_stream` preserves selected engine fields from the stored row. These are useful primitives, but they do not provide an Organizer-owned stable external identity or atomic batch publication.

Therefore the production adapter must not blindly call `create_stream` for every imported row. That would duplicate channels on repeated runs and could overwrite fields the Organizer does not own.

### Required OrangeXCVM extension

Add a dedicated Organizer integration module/API with:
- scoped integration token (read catalog, write catalog; no line/customer or server-control permissions);
- per-destination mapping table: `integration_source_id -> local stream id`, unique per integration;
- category mapping table keyed by stable Organizer category identity;
- batch preview endpoint;
- batch upsert endpoint with idempotency key and manifest hash;
- per-item validation/error response;
- transaction boundaries per batch, with resumable publication jobs;
- audit log identifying integration, publication, counts and operator;
- no automatic deletion of records missing from a later playlist snapshot.

Existing API remains backward compatible. The new endpoint should call the same domain services as the panel UI rather than writing directly to tables.

### Recovery/repair boundary

Do not run automatic schema repair or migrations against a live installation. First reproduce each blocker in a disposable MariaDB copy, add a regression test, then ship a versioned migration with backup/rollback instructions.

## OrangeNextPainel: observed API and required adapter

Inspected:
- `panel/src/np_api.erl`
- `panel/src/np_admin.erl`
- `panel/src/np_import.erl`

The panel's `/api/*` routes require an authenticated session. Admin routes additionally enforce allowed source IP and group permissions. `np_import` imports XC_VM/XUI database backups over SSH; it is not a general M3U ingestion API.

The panel already has catalog resource handling for categories and streams, provider import, logging, cache invalidation and cluster broadcast/control. A safe Organizer integration should use those domain operations.

### Required OrangeNextPainel extension

Add a dedicated authenticated integration route under `/api/admin/organizer/*` with:
- integration token separate from browser session cookies;
- admin-configured IP allowlist and narrow catalog permissions;
- source identity mapping table unique per integration;
- category upsert and stream upsert through existing domain services;
- preview and publish endpoints with idempotency key;
- audit log, cache invalidation and appropriate cluster propagation;
- explicit maximum batch size and request body limits;
- no direct SQL from the Organizer and no replacement of customers, lines, or existing catalog.

The integration must not reuse `np_import`'s destructive `replace` mode. That mode can remove customer and catalog data and is expressly out of scope.

## Organizer implementation phases

### Phase 1 — safe foundation
- connector contract and unit tests;
- destination connection records with secret references (never persist API keys in SQLite plaintext);
- dry-run publication and manifest hashing;
- publication history and retry model.

### Phase 2 — OrangeXCVM adapter
- scoped token connection test;
- read-only category/catalog fetch;
- dedicated upsert API in OrangeXCVM;
- adapter contract tests with a disposable panel database.

### Phase 3 — OrangeNextPainel adapter
- dedicated token route and mapping table;
- read-only catalog fetch and preview;
- idempotent batch upsert;
- tests for main server and cluster propagation.

### Phase 4 — desktop UI and operations
- destination selection and preview;
- publish confirmation;
- progress, item errors, retry failed items;
- compare destination against last published manifest.

## Acceptance criteria

A release is not ready until:
- publishing the same manifest twice creates no duplicates;
- a changed URL updates the mapped stream without changing its identity;
- ambiguous name matches are shown as conflicts, not guessed;
- partial failure can resume without duplicating successful items;
- existing customer lines and unrelated catalog entries remain untouched;
- invalid TLS certificates, unauthorized tokens and expired sessions fail closed;
- audit records contain no API keys, passwords or stream credentials.
