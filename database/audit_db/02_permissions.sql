-- Grant khusus audit_writer pada audit_db (dijalankan setelah schema audit_db dibuat)
GRANT USAGE ON SCHEMA public TO audit_writer;
GRANT SELECT, INSERT ON TABLE audit_records TO audit_writer;
REVOKE UPDATE, DELETE, TRUNCATE ON TABLE audit_records FROM audit_writer, PUBLIC;
