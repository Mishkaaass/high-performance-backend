\set ON_ERROR_STOP on
\getenv app_password LAB_APP_PASSWORD
CREATE ROLE perf_reader LOGIN PASSWORD :'app_password';
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
CREATE SCHEMA perf;
CREATE TABLE perf.dataset (version integer PRIMARY KEY CHECK(version=1));
INSERT INTO perf.dataset VALUES(1);
CREATE TABLE perf.products (
 sku text COLLATE "C" PRIMARY KEY,
 name text NOT NULL,
 price_cents bigint NOT NULL CHECK(price_cents>=0),
 available integer NOT NULL CHECK(available>=0)
);
INSERT INTO perf.products(sku,name,price_cents,available)
SELECT 'sku-'||lpad(i::text,6,'0'), 'Workshop product '||lpad(i::text,6,'0'), 499+(i*37)%25000, i%101
FROM generate_series(1,100000) AS i;
ANALYZE perf.products;
GRANT USAGE ON SCHEMA perf TO perf_reader;
GRANT SELECT ON perf.dataset,perf.products TO perf_reader;
