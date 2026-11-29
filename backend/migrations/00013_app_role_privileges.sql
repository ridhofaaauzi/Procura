-- +goose Up
-- Hak akses minimum untuk role runtime aplikasi `procura_app` (tanpa DDL, tanpa SUPERUSER, bukan pemilik tabel).
-- Role dibuat di luar migration (lihat deploy/db/init-roles.sh); jika belum ada, migration ini tidak melakukan apa pun
-- sehingga lingkungan dev/tes dengan satu role tetap berjalan. Jalankan migration sebagai role pemilik skema.
-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'procura_app') THEN
    EXECUTE format('GRANT CONNECT ON DATABASE %I TO procura_app', current_database());
    GRANT USAGE ON SCHEMA public TO procura_app;
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO procura_app;
    GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO procura_app;
    GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA public TO procura_app;
    -- tabel/sequence/fungsi yang dibuat migration berikutnya oleh role ini otomatis ikut mendapat hak yang sama
    ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO procura_app;
    ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO procura_app;
    ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT EXECUTE ON FUNCTIONS TO procura_app;
    -- audit trail append-only: lapisan hak akses di atas trigger yang sudah ada
    REVOKE UPDATE, DELETE, TRUNCATE ON audit_logs FROM procura_app;
    -- riwayat migration tidak boleh disentuh aplikasi
    REVOKE ALL ON goose_db_version FROM procura_app;
  END IF;
END
$$;
-- +goose StatementEnd

-- +goose Down
-- Hak akses tidak dicabut otomatis agar rollback skema tidak memutus aplikasi yang sedang berjalan.
SELECT 1;
