# Cotinha

Split bills with friends: shared expenses ("cotinhas") split equally, by amount or by weight, partial payments, cancelling out mutual debts, and payments that only close when the person who is owed confirms them.

Live at **https://cotinha.nelsul.com**. Dark only, mobile first. The app's interface is in Brazilian Portuguese; code and docs are in English.

<table>
  <tr>
    <td><img src="docs/screenshots/inicio.jpg" alt="Início: overall balance, a payment waiting for confirmation and balances with each friend" width="250"></td>
    <td><img src="docs/screenshots/nova.jpg" alt="Nova cotinha: a bar tab split by weight, each person with their number of beers" width="250"></td>
    <td><img src="docs/screenshots/cotinha.jpg" alt="A cotinha with its description, progress and who already paid" width="250"></td>
  </tr>
  <tr>
    <td align="center"><b>Início</b><br>Your balance and who owes whom</td>
    <td align="center"><b>Nova cotinha</b><br>Split equally, by amount or by weight</td>
    <td align="center"><b>Cotinha</b><br>Description, photos and who paid</td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/pagar.jpg" alt="Paying a friend: cancel out mutual debts, then a Pix QR code with the amount" width="250"></td>
    <td><img src="docs/screenshots/confirmar.jpg" alt="Confirming a payment with the receipt the friend attached" width="250"></td>
    <td><img src="docs/screenshots/amigos.jpg" alt="Amigos: a friend request and the friends list with balances" width="250"></td>
  </tr>
  <tr>
    <td align="center"><b>Pagar</b><br>Compensate mutual debts, pay by Pix</td>
    <td align="center"><b>Confirmar</b><br>A debt closes only when the receiver confirms</td>
    <td align="center"><b>Amigos</b><br>Find people by @ or QR code</td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/notificacoes.jpg" alt="Notificações: friend requests and payments to confirm" width="250"></td>
    <td><img src="docs/screenshots/estatisticas.jpg" alt="Estatísticas: totals and who owes or paid you the most" width="250"></td>
    <td></td>
  </tr>
  <tr>
    <td align="center"><b>Notificações</b><br>Requests, new cotinhas and payments</td>
    <td align="center"><b>Estatísticas</b><br>Totals and rankings by period</td>
    <td></td>
  </tr>
</table>

<sub>Screenshots at iPhone size from a local copy with made-up people; the Pix key is fictional.</sub>

Want to help? Read [CONTRIBUTING.md](CONTRIBUTING.md). AI coding agents: [AGENTS.md](AGENTS.md).

## How it works

- **One account for every nelsul.com app** ([accounts.nelsul.com](https://github.com/nelsul/accounts)): login with a 6-digit code sent by email (no passwords), name, unique **@handle** and photo, and friends. Logging in to Cotinha logs you in to Games Night too, and friends are the same in both.
- Everyone also has a **Pix key**, kept in Cotinha. Friends find each other by @ or by a QR code (`/add/<handle>`). Requests can be accepted, declined or blocked for 24 hours. Two people can't stop being friends while one owes the other.
- A **cotinha** is created by whoever paid, only with friends, split `equal`, by `amount` or by `weight`. It can have a description and up to 6 photos.
- **Paying (MVP):** the debtor pays by Pix straight to the creditor's key (the app shows a QR and a copy-paste code with the amount), attaches a receipt and marks it as paid. The payment stays `pending` until the **creditor confirms** it. Partial payments are allowed.
- **Compensation:** when two people owe each other, one tap cancels the smaller amount on both sides.
- **History and statistics:** `/cotinhas` lists every cotinha (open, settled, search). Each person can leave a cotinha out of their own statistics. The creator can delete a cotinha while nobody has paid towards it; participants are notified.
- **Notifications** live in the app (`/notificacoes`, the bell on the home screen). Cotinha sends no email. They also arrive as pushes: a cotinha with you, a payment to confirm, yours confirmed or not, debts offset, friend requests. Someone with the Cotinha app gets them there, straight from Cotinha (APNs and FCM); someone with only the [Games Night](https://github.com/nelsul/games-night) app (same login) gets them through Games Night's internal API (`GAMESNIGHT_INTERNAL_URL`, the shared Docker network, the token both share with the account service). A tap opens that page of Cotinha.
- **Phone apps** for iOS (TestFlight) and Android (an APK): the site in a native shell, plus pushes, a balance widget, shortcuts and links that open the app. See [mobile/README.md](mobile/README.md).
- Ready for later: `payments.method` already accepts `pix_auto`, `debit`, `credit` and `apple_pay`, with `fee_cents`, `provider`, `provider_ref` and `confirmed_by = webhook`. The receiver always gets the exact amount; any fee is added on top for the payer.

## Stack

| Part | What |
|---|---|
| `api/` | Go (chi, pgx). Migrations in `api/migrations` are embedded and applied when the API starts. It also serves the built web app. |
| `web/` | SvelteKit 2 / Svelte 5 as a static single-page app. |
| Database | Postgres 17 |
| Pictures | S3-compatible bucket (Cloudflare R2 in production), private, served through short-lived presigned URLs. Profile photos live at the account service. |
| People | The account service: login, profiles and friends for every nelsul.com app |

**Pictures are kept small.** The browser resizes before uploading (longest side 1600 px, WebP or JPEG at ~80% quality); profile photos are cropped in a circle editor and saved as 512×512. The API checks again and re-encodes anything larger as JPEG (`api/image.go`). Re-encoded pictures carry no EXIF metadata, such as GPS location. HEIC files that a browser cannot decode are stored as uploaded.

Money is always integer cents. A payment from A to B is spread over A's open shares in B's cotinhas (`payment_allocations`), oldest first.

## Develop locally

Requires Docker, Go and Node 22+.

```bash
docker compose -f accounts.dev.yml up -d --build  # the shared account service on :8092 (login, profiles, friends)
docker compose -f docker-compose.dev.yml up -d    # Postgres on :5434, local S3 (SeaweedFS) on :8333
./dev.sh                                          # API on :8080
cd web && npm install && npm run dev              # app on http://localhost:5173
```

Test people Ana … Lia (`<handle>@example.test`) are ready in the local account service; login codes are in `docker compose -f accounts.dev.yml logs -f accounts`, and scripts can use the cookie `nelsul_session=tok-<handle>`. See [CONTRIBUTING.md](CONTRIBUTING.md#run-it-locally). Checks before a pull request:

```bash
cd api && gofmt -l . && go vet ./... && go test ./...
cd web && npm run check && npm run build
```

## Deploy

`main` is protected: every change goes through a pull request with the `check` CI job. Merging into `main` runs **Deploy**, which writes `.env` from the `production` environment secrets, ships the code to the VPS over SSH and rebuilds the containers, then runs a smoke test.

Production secrets (GitHub → Settings → Environments → `production`): `POSTGRES_PASSWORD`, `ACCOUNTS_TOKEN` (the account service's `INTERNAL_TOKEN`), `S3_ENDPOINT`, `S3_ACCESS_KEY`, `S3_SECRET_KEY`, `S3_BUCKET`, plus `DEPLOY_SSH_KEY`, `DEPLOY_KNOWN_HOSTS`, `DEPLOY_HOST`.
