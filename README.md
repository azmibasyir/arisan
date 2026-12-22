# Arisan

Service Go untuk **arisan** (undian berkelompok) milik **my-notes** — dipisah jadi
microservice: grup arisan, peserta, jadwal undian, dan riwayat pemenang, dengan
animasi undian (duck race) di frontend my-notes.

> Identity & RBAC tetap di **my-notes** (Rust, `my-notes-api`). Service ini tidak
> menyimpan user, session, atau password — ia hanya menerima `X-User-Id` (UUID)
> yang diforward oleh proxy SvelteKit setelah sesi diverifikasi.

## Arsitektur

```
Browser ──▶ my-notes frontend (SvelteKit)
              ├── /api/arisan/* ──▶ arisan Go (:8094) ──▶ arisan.db
              └── /api/* lainnya ──▶ Rust my-notes-api (:8090)
```

- Proxy SvelteKit (`my-notes/frontend/src/routes/api/arisan/[...path]/+server.ts`)
  memverifikasi sesi dengan `GET /api/auth/me`, memastikan permission `arisan`
  ada, lalu meneruskan `X-User-Id` + `X-Internal-Auth`.
- Service hanya bind `127.0.0.1`. Tanpa `X-Internal-Auth` yang benar → `401`.

## Menjalankan (dev)

Dari `my-notes/`:

```bash
make dev        # Rust 8090 + invoice 8092 + kontrakan 8093 + arisan 8094 + Vite 5173
```

Atau manual:

```bash
cd arisan && go run ./cmd/arisan-api
```

`my-notes/frontend/.env`:

```
API_URL=http://127.0.0.1:8090
INVOICE_API_URL=http://127.0.0.1:8092
INVOICE_INTERNAL_SECRET=dev-insecure-internal-secret
KONTRAKAN_API_URL=http://127.0.0.1:8093
KONTRAKAN_INTERNAL_SECRET=dev-insecure-kontrakan-secret
ARISAN_API_URL=http://127.0.0.1:8094
ARISAN_INTERNAL_SECRET=dev-insecure-arisan-secret
```

Buka `http://localhost:5173` → login → menu **Arisan** di sidebar.

## Env service arisan

| Env | Default | Keterangan |
|---|---|---|
| `ARISAN_ADDR` | `127.0.0.1:8094` | alamat listen |
| `ARISAN_DB` | `data/arisan.db` | file SQLite |
| `ARISAN_INTERNAL_SECRET` | `dev-insecure-arisan-secret` (dev) | shared secret dengan `web.env`; wajib diganti di `APP_ENV=production` |
| `APP_ENV` | — | `production` menolak secret default |

## API

Semua di bawah `/api/arisan` (JSON camelCase; kontrak sama dengan my-notes sebelumnya):

| Method | Path | Keterangan |
|---|---|---|
| GET | `/api/arisan` | `{ groups: [...] }` |
| POST | `/api/arisan` | buat grup (`{ name? }`) → `201` |
| GET | `/api/arisan/{id}` | `{ group, participants, draws }` |
| DELETE | `/api/arisan/{id}` | hapus grup + peserta + riwayat → `204` |
| PUT | `/api/arisan/{id}/settings` | ubah name/amount/cadence/nextDrawAt/raceDurationSeconds |
| POST | `/api/arisan/{id}/participants` | tambah peserta (`{ name }`) → `201` |
| DELETE | `/api/arisan/{id}/participants/{pid}` | hapus peserta → `204` |
| POST | `/api/arisan/{id}/draw` | undi (wajib due + ≥2 peserta) → `{ winner, draw, group, participants, draws }` |
| POST | `/api/arisan/{id}/draws/latest/reset` | batalkan undian terakhir di putaran ini |
| POST | `/api/arisan/{id}/reset` | mulai putaran baru (reset pemenang, cycle +1) |
| GET | `/healthz` | `{ "status": "ok" }` |

Aturan: nama grup 1–80 karakter, peserta 1–60 karakter (maks 50), nominal 0–10⁹,
durasi animasi 5–120 detik, cadence weekly/biweekly/monthly. Semua akses di-scope
ke `X-User-Id`; grup milik akun lain → `404`.

## Migrasi data dari my-notes

Sekali jalan, dari `my-notes/backend/data/my-notes.db` (default):

```bash
./migrate-from-my-notes.sh ../my-notes/backend/data/my-notes.db data/arisan.db
```

Skrip menyalin `arisan_groups`/`arisan_participants`/`arisan_draws` dengan `user_id`
apa adanya (UUID my-notes `users.id`), aman dijalankan ulang. Setelah itu hapus
tabel arisan dari `my-notes.db` bila mau:

```sql
DROP TABLE arisan_draws; DROP TABLE arisan_participants; DROP TABLE arisan_groups;
```

## Deploy

Sama seperti kontrakan: clone repo ini ke `/opt/arisan` (atau mana pun), build
`go build -o arisan-api ./cmd/arisan-api`, jalankan sebagai unit systemd sendiri
bind `127.0.0.1:8094`, lalu set di `my-notes` `/etc/my-notes/web.env`:

```
ARISAN_API_URL=http://127.0.0.1:8094
ARISAN_INTERNAL_SECRET=<random sama dengan ARISAN_INTERNAL_SECRET service>
```

Opsional: kalau service tidak di-deploy, halaman `/arisan` di my-notes menampilkan
error tetapi sisa aplikasi tetap jalan.

## Tests

```bash
go test ./...
```

## Struktur

```
cmd/arisan-api/main.go          # entrypoint
internal/config/config.go       # env + validasi
internal/model/models.go        # JSON contract types
internal/store/sqlite.go        # schema + PRAGMA
internal/store/arisan.go        # queries + transaksi undian/reset
internal/service/arisan.go      # validasi + aturan jadwal
internal/http/handler.go        # chi router + internalAuth
migrate-from-my-notes.sh        # migrasi data sekali jalan
```
