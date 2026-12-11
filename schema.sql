CREATE TABLE users (
  id BIGSERIAL PRIMARY KEY,
  name VARCHAR(255) NOT NULL,
  email VARCHAR(255) NOT NULL UNIQUE,
  email_verified_at TIMESTAMPTZ NULL,
  password VARCHAR(255) NOT NULL,
  remember_token VARCHAR(100) NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO users (name, email, email_verified_at, password, created_at, updated_at)
SELECT
  'User ' || g,
  'user' || g || '@' || (ARRAY['example.com', 'acme.jp', 'clyr.example', 'corp.test', 'dev.local', 'mail.test', 'team.jp', 'demo.org'])[(g % 8) + 1],
  TIMESTAMPTZ '2026-01-01 00:00:00+00' + (g * INTERVAL '1 minute'),
  '$2y$12$abcdefghijklmnopqrstuuABCDEFGHIJKLMNOPQRSTUVWXYZ01234',
  TIMESTAMPTZ '2026-01-01 00:00:00+00' + (g * INTERVAL '1 minute'),
  TIMESTAMPTZ '2026-01-01 00:00:00+00' + (g * INTERVAL '1 minute')
FROM generate_series(1, 1000) AS g;

ANALYZE users;
