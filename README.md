# laravel-rust-go-benchmark

2026年12月に公開された **Laravel Rust**（`laravel-rust v0.3.0`）および **Laravel Go**（`go.laravel.com v0.3.0`）と、従来の **Laravel PHP 12**（`v12.77.0` / PHP 8.3-FPM + OPCache + Nginx）を、同一の PostgreSQL 16・同一テーブル・同一ORMクエリで実測比較したベンチマークリポジトリです。

## 検証対象と構成

- **Laravel Rust**: `laravel-rust v0.3.0` / Rust `1.100.1`（Axum + Tokio + mimalloc）、内蔵HTTPサーバー
- **Laravel Go**: `go.laravel.com v0.3.0` / Go `1.27.5`（`net/http` + pgx）、内蔵HTTPサーバー
- **Laravel PHP 12**: `laravel/framework v12.77.0` / PHP 8.3-FPM（`pm=static`, `pm.max_children=32`, OPCache有効, `validate_timestamps=0`）＋ Nginx 1.27
- **DB**: PostgreSQL 16（`users` テーブル 1,000件、接続プール上限 32）
- **負荷生成**: マルチコアGo製 HTTP/1.1 Keep-Alive クライアント（`bench/main.go`）
- **実行環境**: Docker Compose（Apple Silicon、`internal: true` 隔離ネットワーク）

## 再現手順

```bash
mkdir -p bin

# 1. Laravel PHP 12 の依存取得（--no-scripts）
docker run --rm --cap-drop=ALL --security-opt=no-new-privileges \
  -v "$(pwd):/work" -w /work/laravel-php \
  composer:2 composer install --no-scripts --no-dev --optimize-autoloader --ignore-platform-reqs

# 2. Laravel Go バイナリのビルド
docker run --rm --cap-drop=ALL --security-opt=no-new-privileges \
  -v "$(pwd):/work" -w /work/laravel-go \
  golang:bookworm sh -c "CGO_ENABLED=0 go build -o /work/bin/laravel-go ."

# 3. Laravel Rust リリースバイナリのビルド
docker run --rm --cap-drop=ALL --security-opt=no-new-privileges \
  -v "$(pwd):/work" -w /work/laravel-rust \
  rust:slim sh -c "cargo build --release && cp target/release/laravel-rust-skeleton /work/bin/laravel-rust"

# 4. ベンチマークランナーのビルド
docker run --rm --cap-drop=ALL --security-opt=no-new-privileges \
  -v "$(pwd):/work" -w /work/bench \
  golang:bookworm sh -c "CGO_ENABLED=0 go build -o /work/bin/bench-runner main.go"

# 5. 隔離ネットワーク内で計測し、完了後に破棄
docker compose up -d db laravel-rust laravel-go laravel-php-fpm laravel-php-web
docker compose run --rm bench
docker stats --no-stream
docker compose down -v
```

## 実測結果（エラー件数はすべて 0 件）

### 1. `GET /api/ping`（DBアクセスなし、同時接続50）

| フレームワーク | req/sec | 平均 | 中央値 (p50) | p95 |
|---|---:|---:|---:|---:|
| Laravel Rust (`v0.3.0`) | 111,477.5 | 0.45 ms | 0.27 ms | 1.37 ms |
| Laravel Go (`v0.3.0`) | 91,095.9 | 0.55 ms | 0.28 ms | 1.80 ms |
| Laravel PHP 12 (`FPM+OPCache`) | 1,004.9 | 49.59 ms | 47.51 ms | 75.92 ms |

### 2. `GET /api/users`（10件一覧取得・ORM経由、同時接続50・5,000リクエスト）

| フレームワーク | req/sec | 平均 | 中央値 (p50) | p95 |
|---|---:|---:|---:|---:|
| Laravel Rust (`v0.3.0`) | 50,090.7 | 0.99 ms | 0.85 ms | 2.17 ms |
| Laravel Go (`v0.3.0`) | 48,548.1 | 1.02 ms | 0.83 ms | 2.47 ms |
| Laravel PHP 12 (`FPM+OPCache`) | 1,004.3 | 49.68 ms | 48.29 ms | 72.48 ms |

### 3. `GET /api/users/1`（1件取得・ORM経由、同時接続50・5,000リクエスト）

| フレームワーク | req/sec | 平均 | 中央値 (p50) | p95 |
|---|---:|---:|---:|---:|
| Laravel Go (`v0.3.0`) | 57,218.4 | 0.87 ms | 0.70 ms | 2.00 ms |
| Laravel Rust (`v0.3.0`) | 52,357.4 | 0.95 ms | 0.79 ms | 2.08 ms |
| Laravel PHP 12 (`FPM+OPCache`) | 1,027.8 | 48.55 ms | 47.06 ms | 70.79 ms |

### 4. `GET /api/users-summary`（1,000件ORM取得＋アプリ側ドメイン集計、同時接続25・1,000リクエスト）

| フレームワーク | req/sec | 平均 | 中央値 (p50) | p95 |
|---|---:|---:|---:|---:|
| Laravel Rust (`v0.3.0`) | 9,308.6 | 2.66 ms | 2.38 ms | 4.96 ms |
| Laravel Go (`v0.3.0`) | 4,442.5 | 5.60 ms | 5.12 ms | 11.99 ms |
| Laravel PHP 12 (`FPM+OPCache`) | 829.2 | 30.01 ms | 29.18 ms | 47.55 ms |

### 5. ビルド時間・バイナリサイズ・メモリ使用量

| 項目 | Laravel Rust (`v0.3.0`) | Laravel Go (`v0.3.0`) | Laravel PHP 12 (`FPM+OPCache`) |
|---|---:|---:|---:|
| 初回フルビルド時間（依存取得含む） | 88.4秒 | 16.3秒 | ビルド不要 |
| 実行バイナリサイズ | 54 MB | 47 MB | - |
| 起動直後のコンテナメモリ | 16.7 MiB | 4.0 MiB | 30.1 MiB（FPM+Nginx） |
| 計測直後のコンテナメモリ | 103.6 MiB | 32.2 MiB | 149.3 MiB（FPM 137.6 + Nginx 11.7） |

## ライセンス

MIT License（[LICENSE](./LICENSE)）
