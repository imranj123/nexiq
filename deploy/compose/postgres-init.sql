-- The cloud's database login for local development, CI and the kind smoke
-- test. It must be an ordinary role: Postgres skips row-level security for a
-- superuser (and for BYPASSRLS), and the cloud refuses such a login outside
-- development. CREATEDB is for the tests, which create a database each.
--
-- The official postgres image runs this once, when it initialises an empty
-- data directory, as its superuser (POSTGRES_USER=postgres).
CREATE ROLE nexiq LOGIN CREATEDB PASSWORD 'nexiq';
CREATE DATABASE nexiq OWNER nexiq;
