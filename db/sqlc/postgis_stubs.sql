-- PostGIS schema-only stubs for sqlc type inference.
-- Never executed against PostgreSQL (Goose runs db/migrations/*.sql only).

CREATE TYPE geometry;
CREATE TYPE geography;

CREATE FUNCTION ST_SetSRID(geom geometry, srid integer) RETURNS geometry AS '' LANGUAGE SQL;
CREATE FUNCTION ST_MakePoint(x double precision, y double precision) RETURNS geometry AS '' LANGUAGE SQL;
CREATE FUNCTION ST_Transform(geom geometry, srid integer) RETURNS geometry AS '' LANGUAGE SQL;
CREATE FUNCTION ST_StartPoint(geom geometry) RETURNS geometry AS '' LANGUAGE SQL;
CREATE FUNCTION ST_EndPoint(geom geometry) RETURNS geometry AS '' LANGUAGE SQL;
CREATE FUNCTION ST_Length(geog geography) RETURNS double precision AS '' LANGUAGE SQL;
CREATE FUNCTION ST_Expand(geom geometry, units double precision) RETURNS geometry AS '' LANGUAGE SQL;
CREATE FUNCTION ST_DWithin(geog1 geography, geog2 geography, distance_meters double precision) RETURNS boolean AS '' LANGUAGE SQL;
CREATE FUNCTION ST_MakeLine(geom geometry) RETURNS geometry AS '' LANGUAGE SQL;
CREATE FUNCTION ST_HausdorffDistance(geom1 geometry, geom2 geometry) RETURNS double precision AS '' LANGUAGE SQL;
CREATE FUNCTION ST_MakeEnvelope(xmin double precision, ymin double precision, xmax double precision, ymax double precision, srid integer) RETURNS geometry AS '' LANGUAGE SQL;
CREATE FUNCTION ST_Intersects(geom1 geometry, geom2 geometry) RETURNS boolean AS '' LANGUAGE SQL;
CREATE FUNCTION ST_X(geom geometry) RETURNS double precision AS '' LANGUAGE SQL;
CREATE FUNCTION ST_Y(geom geometry) RETURNS double precision AS '' LANGUAGE SQL;
CREATE FUNCTION ST_SnapToGrid(geom geometry, size double precision) RETURNS geometry AS '' LANGUAGE SQL;
CREATE FUNCTION ST_Centroid(geom geometry) RETURNS geometry AS '' LANGUAGE SQL;
CREATE FUNCTION ST_AsGeoJSON(geom geometry) RETURNS text AS '' LANGUAGE SQL;
CREATE FUNCTION ST_AsEncodedPolyline(geom geometry, precision integer) RETURNS text AS '' LANGUAGE SQL;
CREATE FUNCTION ST_SimplifyPreserveTopology(geom geometry, tolerance double precision) RETURNS geometry AS '' LANGUAGE SQL;
CREATE FUNCTION ST_GeomFromEWKT(ewkt text) RETURNS geometry AS '' LANGUAGE SQL;
CREATE FUNCTION ST_AsEWKT(geom geometry) RETURNS text AS '' LANGUAGE SQL;
CREATE FUNCTION ST_AsEWKB(geom geometry) RETURNS bytea AS '' LANGUAGE SQL;
