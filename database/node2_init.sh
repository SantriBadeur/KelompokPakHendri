#!/bin/sh
set -e

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" <<-EOSQL
    CREATE USER payment_svc WITH PASSWORD '${PAYMENT_DB_PASSWORD}';
    CREATE USER inventory_svc WITH PASSWORD '${INVENTORY_DB_PASSWORD}';
    CREATE USER notification_svc WITH PASSWORD '${NOTIFICATION_DB_PASSWORD}';
    CREATE USER audit_writer WITH PASSWORD '${AUDIT_DB_PASSWORD}';
    CREATE USER warehouse_svc WITH PASSWORD '${WAREHOUSE_DB_PASSWORD}';

    CREATE DATABASE payment_db OWNER payment_svc;
    CREATE DATABASE inventory_db OWNER inventory_svc;
    CREATE DATABASE notification_db OWNER notification_svc;
    CREATE DATABASE audit_db;
    CREATE DATABASE warehouse_db OWNER warehouse_svc;

    REVOKE ALL ON DATABASE payment_db FROM PUBLIC;
    REVOKE ALL ON DATABASE inventory_db FROM PUBLIC;
    REVOKE ALL ON DATABASE notification_db FROM PUBLIC;
    REVOKE ALL ON DATABASE audit_db FROM PUBLIC;
    REVOKE ALL ON DATABASE warehouse_db FROM PUBLIC;

    GRANT CONNECT ON DATABASE audit_db TO audit_writer;
EOSQL

psql -v ON_ERROR_STOP=1 --username "payment_svc" --dbname "payment_db" -f /docker-entrypoint-initdb.d/sql/payment_db/01_init.sql
psql -v ON_ERROR_STOP=1 --username "inventory_svc" --dbname "inventory_db" -f /docker-entrypoint-initdb.d/sql/inventory_db/01_init.sql
psql -v ON_ERROR_STOP=1 --username "notification_svc" --dbname "notification_db" -f /docker-entrypoint-initdb.d/sql/notification_db/01_init.sql
psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "audit_db" -f /docker-entrypoint-initdb.d/sql/audit_db/01_init.sql
psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "audit_db" -f /docker-entrypoint-initdb.d/sql/audit_db/02_permissions.sql
psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "warehouse_db" -f /docker-entrypoint-initdb.d/sql/warehouse_db/01_init.sql
