-- name: Projets :many
SELECT * FROM projets ORDER BY id;

-- name: ProjetsParID :many
SELECT * FROM projets WHERE id IN (sqlc.slice('ids'));

-- name: TachesDuProjet :many
SELECT * FROM taches WHERE projet_id = ? ORDER BY id;

-- name: TachesDesProjets :many
SELECT * FROM taches WHERE projet_id IN (sqlc.slice('projet_ids')) ORDER BY id;

-- name: Tache :one
SELECT * FROM taches WHERE id = ?;

-- name: CreeProjet :one
INSERT INTO projets (nom) VALUES (?) RETURNING *;

-- name: CreeTache :one
INSERT INTO taches (projet_id, titre) VALUES (?, ?) RETURNING *;

-- name: TermineTache :one
UPDATE taches SET faite = TRUE WHERE id = ? RETURNING *;
