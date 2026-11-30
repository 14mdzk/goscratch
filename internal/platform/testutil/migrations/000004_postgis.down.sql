-- Retired in ADR-013: PostGIS is now opt-in (see docs/recipes/postgis.md).
-- Kept as a no-op stub so full down rollbacks remain continuous without
-- dropping PostGIS extensions on databases that opted into spatial tables.
SELECT 1;
