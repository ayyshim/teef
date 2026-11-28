# Allowed email domains

The Operator can limit who can **create an account** through a magic link to a list of email domains.
An empty list keeps today's behavior, where any email can sign up.

- Baseline: `main` @ `83e69b4`. Find code by symbol name; line numbers drift.
- Branch: `feat/allowed-email-domains`.
- Worktree: `/Users/odin/Workspace/own/teef/.worktrees/allowed-email-domains`.
- Owners: David `backend/`, Ada `frontend/`, Maya QA (`.teef-media/allowed-email-domains/`).

## How sign-up works today

- There is no separate sign-up step. `POST /api/auth/magic-link` (`handleRequestMagicLink`) issues a link for any email that passes the basic check: it contains `@` and is at least 5 characters long.
- `Store.ConsumeMagicLink` looks up the user by email with `strings.EqualFold`. **If no user exists, it creates one.** That is the sign-up.
- So an "existing account" is a `users` entry with that email at the moment the link is requested or used.
- Errors come back as `{"error": "<message>"}`. The frontend's `request()` throws `data.error`, and `AuthGate` shows it in its error banner.

## 1. Field

| Layer | Shape |
|---|---|
| Go `domain.HubSettings` | `` AllowedEmailDomains []string `json:"allowedEmailDomains,omitempty"` ``, after `AdminEmail`. Stored already normalized. |
| `MaskedCopy` (`GET`/`PUT /api/settings` response) | Top-level `"allowedEmailDomains": string[]`. Always an array: `[]` when unset, never `null`. |
| `setupPayload` (`PUT /api/settings` body) | `` AllowedEmailDomains *[]string `json:"allowedEmailDomains,omitempty"` ``. Omitted or `null` leaves the list unchanged. An array replaces the list, and `[]` clears it. |
| TS `HubSettingsMasked` / `SetupPayload` | `allowedEmailDomains: string[]` / `allowedEmailDomains?: string[]` |

- The field is top level, not inside `email`.
  - `EmailConfig` holds delivery settings. It is passed to `SendEmail`, test-email and `mergeEmailSecrets`.
  - `handleUpdateSettings` overwrites email fields unconditionally. A nested field that a client left out would silently clear the list and open sign-ups to everyone.
- `POST /api/setup/complete` ignores the field. The setup wizard does not show it.
- **No migration.** Settings load from the JSON state snapshot: the state file, or the Postgres `hub_state_snapshots` table.
  - The `hub_settings` table is only a write-only mirror for inspection. It does not get a new column.
  - Old state has no list, so it still allows any email.

## 2. Normalization (the backend decides)

`auth.NormalizeEmailDomains(in []string) ([]string, error)` handles each entry in order:

1. Trim whitespace, lowercase it, and strip **one** leading `@`.
2. Skip the entry if it is now empty.
3. Validate it. The first invalid entry fails the whole call.
4. Drop duplicates, keeping the first one in input order.

An entry is valid only if it is at most 253 characters and matches:

```
^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$
```

In words: two or more labels separated by dots. Each label is 1–63 characters of `a-z`, `0-9` and `-`, and does not start or end with `-`.

| Input | Result |
|---|---|
| `acme.com`, ` @ACME.com `, `Acme.Com` | `acme.com`, kept once |
| `eng.acme.co.uk`, `xn--bcher-kva.de` | kept |
| `""`, `"  "` | skipped |
| `acme`, `localhost` | invalid: no dot |
| `foo bar.com` | invalid: space |
| `bob@acme.com`, `@@acme.com` | invalid: `@` inside the domain |
| `*.acme.com`, `https://acme.com`, `acme.com:443`, `acme_corp.com` | invalid characters |
| `acme.com.`, `.acme.com`, `acme..com`, `-acme.com` | invalid labels |
| `bücher.de` | invalid: enter the punycode form |

If any entry is invalid, `PUT /api/settings` returns `400` and saves **nothing**, including the other fields in that request.
The body is `{"error":"invalid allowed domain \"foo bar.com\""}`, built with `fmt.Errorf("invalid allowed domain %q", trimmedEntry)`.

## 3. Matching

`auth.EmailDomainAllowed(email string, allowed []string) bool`:

- If `allowed` is empty, it returns `true`.
- Otherwise it trims and lowercases the email and takes everything after the **first** `@` as the domain. If there is no `@`, it returns `false`.
- It returns `true` only when the domain is **exactly** equal to an entry. There is no suffix, subdomain or wildcard matching.

With `allowed = ["acme.com"]`:

| Email | Allowed |
|---|---|
| `bob@acme.com`, ` Bob@ACME.com ` | yes |
| `bob@notacme.com`, `bob@acme.co`, `bob@acme.com.evil.io` | no |
| `bob@eng.acme.com` | no. Add `eng.acme.com` to the list to allow it. |
| `bob@evil.io@acme.com` | no. The domain is `evil.io@acme.com`. |

## 4. Gate

An email may get a magic link if **it already has an account, or `EmailDomainAllowed(email, settings.AllowedEmailDomains)` is true**.

| Account exists | Domain listed | `POST /api/auth/magic-link` | `/api/auth/verify` |
|---|---|---|---|
| yes | any | 200, as today | 200, as today |
| no | yes, or the list is empty | 200 | 200, account created |
| no | no | **403** | **403** (link was issued before the list changed) |

- Existing accounts are never blocked, and that includes the admin. Magic link is the only way to sign in, and there is no user management to undo a lockout.
- **403 body** from both endpoints: `{"error":"this email domain is not allowed to sign up"}`.
- On magic-link, the existing `400` checks (bad body, bad email) run first, then the gate.
- When magic-link returns `403`:
  - no token is generated;
  - no `MagicLink` is stored;
  - no email is sent;
  - there is no `devMagicLink` or `devToken`.
- When verify returns `403`, no user, session or cookie is created. The link stays consumed, because links are single-use.
- Verify's other failures still return `401 "magic link is invalid or expired"`.

## 5. Backend (David, `backend/`)

1. `domain/models.go`: add the field. Add `"allowedEmailDomains"` to `MaskedCopy`, and emit `[]string{}` when the list is nil.
2. `auth/domains.go` and `domains_test.go`: the two pure functions above. Add no new dependencies.
3. `store/store.go`:
   - Add `ErrDomainNotAllowed`.
   - Move the `EqualFold` loop out of `ConsumeMagicLink` into `userByEmailLocked(email) (domain.User, bool)`.
   - In `CreateMagicLink`, take the lock first, run the gate, and return `ErrDomainNotAllowed` **before** calling `GenerateToken`.
   - In the not-found branch of `ConsumeMagicLink`, check `EmailDomainAllowed` before creating the user.
   - Both checks read `s.settings` while holding `s.mu`, so the check and the user lookup or creation happen together.
4. `api/setup_handlers.go`:
   - Add the pointer field to `setupPayload`.
   - In `handleUpdateSettings`, normalize **before** calling `UpdateSettings`. On error, return `400`.
   - Assign the list only when the pointer is not nil.
5. `api/auth_handlers.go`: in `handleRequestMagicLink` and `handleVerifyMagicLink`, map `errors.Is(err, store.ErrDomainNotAllowed)` to `403`.
6. Tests. Run `go vet ./...` and `go test -race ./...` from `backend/`.
   - Table tests for sections 2 and 3.
   - API tests:
     - PUT normalizes the list, and GET returns it.
     - An invalid entry returns `400` and leaves the settings unchanged.
     - A PUT without the field keeps the list, and `[]` clears it.
     - A new email on a listed domain gets `200`.
     - A new email on an unlisted domain gets `403` with the exact body and no `devToken`.
     - An existing account on an unlisted domain gets `200`.
     - A stale link gets `403` with no `Set-Cookie`. It was requested while the list was empty and verified after the list was set.

## 6. Frontend (Ada, `frontend/`)

1. `lib/api.ts`: add the types from section 1.
2. `SecurityModal.tsx`: in the **Instance, Email & Discord** tab, add a card between **Email Delivery** and **Discord Orchestrator Webhooks**.
   - Style it like the cards around it. It is always visible, whatever the email provider.
   - Header: the `ShieldCheck` icon (already imported) and **Allowed Domains**.
   - One `<input>` with `inputCls font-mono`, `aria-label="Allowed domains"` and placeholder `acme.com, partner.io`.
   - Helper text, 11px and muted: *Only emails at these domains can create an account. Existing accounts can still sign in. Leave empty to allow any email.*
   - Keep the raw text in state:
     - On load, set it to `(s.allowedEmailDomains ?? []).join(', ')`.
     - On save, send `text.split(/[\s,]+/).filter(Boolean)`, **but only when `loadedSettings` is set**, so a failed load never clears the list.
     - After save, refill the text from `updated.allowedEmailDomains`, which holds the normalized values.
   - Both tabs save through `handleSaveHubSettings`, so the list is kept no matter which tab saves.
   - Do not validate on the client. The server's `400` message appears in the existing error banner.
3. `AuthGate.tsx` and `SetupWizard.tsx`: **no change**. The existing banner already shows the 403 message.

## 7. QA (Maya)

Run an isolated hub. Do not touch `~/.teef` or Postgres.

```sh
cd backend && DATABASE_URL= go run ./cmd/teef start --foreground --sim --no-sidecar \
  --addr :8091 --state-file /private/tmp/teef-allowed-domains/hub-state.json
cd frontend && VITE_HUB_URL=http://localhost:8091 npx vite --port 3091
```

Leave the email provider on **Console (Dev)**. The login page then shows the sign-in link, so you need no SMTP.

1. Complete setup as `admin@gmail.com`.
2. Save `@ACME.com, partner.io, acme.com`. The field shows `acme.com, partner.io`.
3. Save `acme`. The banner shows `invalid allowed domain "acme"`. After a reload, the previous list is still there.
4. Sign out.
   - `x@notacme.com` shows `this email domain is not allowed to sign up` and no link.
   - `new@acme.com` gets a link and signs in.
5. `admin@gmail.com` (existing account, unlisted domain) still gets a link.
6. Stale link:
   1. Clear the list.
   2. Request a link for `late@gmail.com`.
   3. Set the list to `acme.com`.
   4. Open the link. Expect the 403 message and no session.
7. Clear the field and save. Any email gets a link again.
8. Check the API with `curl`:
   - `POST /api/auth/magic-link` with `{"email":"x@notacme.com"}` returns `403` with the exact body.
   - With `x@acme.com` it returns `200`.

Save screenshots in `/Users/odin/Workspace/own/teef/.teef-media/allowed-email-domains/`.

## Notes

- **Console (Dev) mode does not prove anyone owns an email.** With no delivery set up, the API returns the sign-in link itself. Anyone can then sign in as any address on a listed domain, or as any existing account. The list only protects sign-ups once email delivery is configured. This is existing behavior and outside this feature.
- **Rejected alternatives:**
  - Suffix or wildcard matching. It surprises people, and a careless suffix check lets `notacme.com` match `acme.com`.
  - Blocking existing accounts too. It would lock people out.
  - Answering 200 for blocked emails to hide which accounts exist. The user would wait for an email that never arrives. The trade-off we accept: a 200 vs a 403 tells an outsider whether an unlisted address already has an account.
