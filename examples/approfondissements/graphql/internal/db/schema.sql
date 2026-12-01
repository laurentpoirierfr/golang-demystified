CREATE TABLE projets (
  id  INTEGER PRIMARY KEY,
  nom TEXT    NOT NULL
);

CREATE TABLE taches (
  id        INTEGER PRIMARY KEY,
  projet_id INTEGER NOT NULL REFERENCES projets (id),
  titre     TEXT    NOT NULL,
  faite     BOOLEAN NOT NULL DEFAULT FALSE
);

CREATE INDEX taches_projet ON taches (projet_id);
