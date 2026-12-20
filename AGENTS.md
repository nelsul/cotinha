# AGENTS.md

Guide for AI coding agents working in this repo. Humans: start with [README.md](README.md) and [CONTRIBUTING.md](CONTRIBUTING.md); this file sums up what an agent needs.

## The project

Cotinha splits bills between friends: shared expenses ("cotinhas") split equally, by amount or by weight, paid by Pix straight to the creditor's key, with receipts and the creditor's confirmation. Live at https://cotinha.nelsul.com. The owner is Nelson.

| Folder | What | Stack |
|---|---|---|
| `api/` | JSON API under `/api`, also serves the built web app | Go, chi, pgx, PostgreSQL 17, S3-compatible storage (Cloudflare R2 in production) |
| `web/` | The app people use | SvelteKit 2 (static SPA), Svelte 5 runes, TypeScript |
| `mobile/` | iOS and Android apps: a native shell around the live site (iOS 26 / Android 16 and later), as Games Night's | Capacitor 9, Swift, Kotlin |
| `.github/workflows/` | `ci.yml` (`check`) and `deploy.yml` | GitHub Actions, deploy over SSH to Docker on a VPS |

Key ideas: money is integer cents; a payment from A to B is spread over A's open shares in B's cotinhas (`payment_allocations`, oldest first); a payment is `pending` until the payee confirms it; `payments.method` is ready for `pix_auto`, `debit`, `credit` and `apple_pay`, but the app only creates `pix_manual` and `compensation` today. Notifications live in the app; Cotinha sends no email. They also go out as pushes, once each: to the person's phones with the Cotinha app (`devices`, `api/push.go` and `api/pushes.go`), else through the Games Night app (`api/gamesnight.go`).

**People come from the account service** ([nelsul/accounts](https://github.com/nelsul/accounts), accounts.nelsul.com), shared by every nelsul.com app: login, name, @, photo and friends live there. The app calls it from the browser (`accounts` in `web/src/lib/api.ts`); the API asks it who a session belongs to (`api/accounts.go`) and keeps a local `users` row per account (`account_id`, a copy of name, @ and photo, and the Pix key) for its own tables. The account service tells Cotinha about friend requests (they become notifications) and asks it before two people stop being friends (not while one owes the other).

## Rules

### Secrets and privacy (most important)

- **Never commit or print secrets**: `.env`, R2 keys, SMTP credentials, the database password, server addresses, SSH keys. The repo is **public**.
- Never put real people's email addresses or Pix keys in code, tests, screenshots, commits, issues or PRs. Test people use `@example.test`.
- Before every push, check the diff and new files for anything secret-looking.

### Workflow

- `main` is protected: work on a branch and open a PR. Never push to `main`.
- **Merging a PR that touches `api/`, `web/`, `Dockerfile`, `docker-compose.yml` or the workflows deploys to production.** Treat a merge as a deploy.
- CI's `check` job must pass: `gofmt`, `go vet`, `go test`, `npm run check`, `npm run build`.
- Merge with squash. Commit messages and PR descriptions are in English.

### Test locally first

- Run changes locally: `docker compose -f accounts.dev.yml up -d --build` (the account service), `docker compose -f docker-compose.dev.yml up -d` (Postgres and S3), `./dev.sh`, `npm run dev` in `web/`. CONTRIBUTING.md → Run it locally has the details.
- Test people Ana … Lia (`<handle>@example.test`) exist in the local account service. Act as one with the cookie `nelsul_session=tok-<handle>`; login codes are in `docker compose -f accounts.dev.yml logs accounts`. **Never send real emails while testing.**
- Go tests use a fake account service (`api/accounts_test.go`). The ones that need a database run with `TEST_DATABASE_URL=postgres://cotinha:cotinha@127.0.0.1:5434/cotinha` and are skipped without it.
- **Never run migrations or test writes against production.** Production applies `api/migrations/*.sql` by itself when the API starts. Add new numbered files; never edit one already on `main`.

### The phone apps

- The apps ([mobile/README.md](mobile/README.md)) load the site itself, so every deploy reaches them; the site calls the native side only when `isApp()` (`web/src/lib/native.ts`). A sync with `CT_APP_URL` bakes a dev URL into the build: **sync again without `CT_APP_URL` before committing**.
- **After a release, `api/release.json`** gets the new version, build and address of that app, once the APK is at its address and the TestFlight build is processed: older apps show a notice on the home page that sends people there (`GET /api/app/release`). Never point it at a build people can't get yet.

### Language and look

- Everything people see is in **Portuguese (pt-BR)**, API error messages included. Code, comments, commits and docs are in English.
- **Dark only**, the "Roda" look: tokens in `web/src/app.css`, icons in `web/src/lib/components/Icon.svelte`. No new colors or emoji in the UI.
- Mobile first: check at ~390 px; nothing should scroll sideways. Buttons at least 44 px.
