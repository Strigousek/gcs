// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.
//
// This Source Code Form is "Incompatible With Secondary Licenses", as
// defined by the Mozilla Public License, version 2.0.

// Package store keeps the web server's users, sessions and characters in a SQLite database.
package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// SessionDuration is how long a login lasts.
const SessionDuration = 30 * 24 * time.Hour

var (
	// ErrNotFound is returned when what was asked for does not exist.
	ErrNotFound = errors.New("not found")
	// ErrExists is returned when a user of the same name, or a first user, already exists.
	ErrExists = errors.New("already exists")
	// ErrConflict is returned when a character has changed since the version a change is based on.
	ErrConflict = errors.New("changed in the meantime")
)

// Role is what a user may do.
type Role string

// The roles. A GM manages the players and has access to every character.
const (
	RoleGM     Role = "gm"
	RolePlayer Role = "player"
)

// User is someone who can log in.
type User struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Role Role   `json:"role"`
}

// Kind is what a character file is used for.
type Kind string

// The kinds of character files. Loot is what the GM has for the players to find.
const (
	KindCharacter Kind = "character"
	KindLoot      Kind = "loot"
)

// Character describes a stored character file.
type Character struct {
	ID        int64     `json:"id"`
	OwnerID   int64     `json:"ownerId"`
	OwnerName string    `json:"ownerName"`
	Name      string    `json:"name"`
	Points    string    `json:"points"`
	UpdatedAt time.Time `json:"updatedAt"`
	Version   int64     `json:"version"` // Grows with every change
	Kind      Kind      `json:"kind"`
	Shared    bool      `json:"shared"` // Whether all players can see it, which is only for loot
	CanUndo   bool      `json:"canUndo"`
	CanRedo   bool      `json:"canRedo"`
}

// File is a character file as of a version.
type File struct {
	Data    []byte
	Version int64
}

// Store is the database. It is safe for concurrent use.
type Store struct {
	db  *sql.DB
	now func() time.Time
}

// migrations holds the statements that bring a database from the version of their index to the next one. Only ever
// append to it.
var migrations = []string{`
CREATE TABLE users (
	id INTEGER PRIMARY KEY,
	name TEXT NOT NULL,
	name_key TEXT NOT NULL UNIQUE,
	role TEXT NOT NULL,
	password_hash TEXT NOT NULL
) STRICT;
CREATE TABLE sessions (
	token_hash BLOB PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	expires INTEGER NOT NULL
) STRICT;
CREATE TABLE characters (
	id INTEGER PRIMARY KEY,
	owner_id INTEGER NOT NULL REFERENCES users(id),
	name TEXT NOT NULL,
	points TEXT NOT NULL,
	updated INTEGER NOT NULL,
	data BLOB NOT NULL
) STRICT;
CREATE INDEX characters_owner ON characters(owner_id);
`, `
ALTER TABLE characters ADD COLUMN version INTEGER NOT NULL DEFAULT 1;
ALTER TABLE characters ADD COLUMN position INTEGER NOT NULL DEFAULT 0;
ALTER TABLE characters ADD COLUMN last_edit TEXT NOT NULL DEFAULT '';
CREATE TABLE revisions (
	character_id INTEGER NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
	position INTEGER NOT NULL,
	name TEXT NOT NULL,
	points TEXT NOT NULL,
	data BLOB NOT NULL,
	PRIMARY KEY (character_id, position)
) STRICT;
`, `
ALTER TABLE characters DROP COLUMN last_edit;
ALTER TABLE characters ADD COLUMN creation_key TEXT;
CREATE UNIQUE INDEX characters_creation ON characters(owner_id, creation_key);
CREATE TABLE edits (
	id INTEGER PRIMARY KEY,
	character_id INTEGER NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
	key TEXT NOT NULL,
	UNIQUE (character_id, key)
) STRICT;
`, `
ALTER TABLE characters ADD COLUMN kind TEXT NOT NULL DEFAULT 'character';
ALTER TABLE characters ADD COLUMN shared INTEGER NOT NULL DEFAULT 0;
`}

// Open opens the database at path, creating or upgrading it as needed.
func Open(path string) (*Store, error) {
	dsn := url.URL{Scheme: "file", OmitHost: true, Path: filepath.ToSlash(path), RawQuery: url.Values{
		"_pragma": {"foreign_keys(1)", "busy_timeout(5000)", "journal_mode(WAL)"},
		"_txlock": {"immediate"},
	}.Encode()}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	s := &Store{db: db, now: time.Now}
	if err = s.migrate(context.Background()); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate(ctx context.Context) error {
	return s.update(ctx, func(tx *sql.Tx) error {
		var version int
		if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
			return err
		}
		if version > len(migrations) {
			return errors.New("the database was written by a newer version")
		}
		for ; version < len(migrations); version++ {
			if _, err := tx.ExecContext(ctx, migrations[version]); err != nil {
				return err
			}
		}
		// A pragma takes no parameters. PRAGMA user_version is transactional.
		_, err := tx.ExecContext(ctx, "PRAGMA user_version = "+strconv.Itoa(version))
		return err
	})
}

func (s *Store) update(ctx context.Context, f func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err = f(tx); err != nil {
		return errors.Join(err, tx.Rollback())
	}
	return tx.Commit()
}

func nameKey(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// HasUsers returns whether the first user has been created.
func (s *Store) HasUsers(ctx context.Context) (bool, error) {
	var has bool
	err := s.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM users)").Scan(&has)
	return has, err
}

// CreateFirstUser creates the GM that sets the server up. It returns ErrExists once there is any user.
func (s *Store) CreateFirstUser(ctx context.Context, name, passwordHash string) (*User, error) {
	return s.createUser(ctx, name, passwordHash, RoleGM, "WHERE NOT EXISTS (SELECT 1 FROM users)")
}

// CreateUser creates a user. It returns ErrExists if the name, ignoring case, is taken.
func (s *Store) CreateUser(ctx context.Context, name, passwordHash string, role Role) (*User, error) {
	return s.createUser(ctx, name, passwordHash, role, "")
}

func (s *Store) createUser(ctx context.Context, name, passwordHash string, role Role, where string) (*User, error) {
	user := &User{Name: strings.TrimSpace(name), Role: role}
	err := s.db.QueryRowContext(ctx, "INSERT INTO users (name, name_key, role, password_hash) SELECT ?, ?, ?, ? "+
		where+" RETURNING id", user.Name, nameKey(name), role, passwordHash).Scan(&user.ID)
	var sqliteErr *sqlite.Error
	switch {
	case errors.Is(err, sql.ErrNoRows),
		errors.As(err, &sqliteErr) && sqliteErr.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE:
		return nil, ErrExists
	case err != nil:
		return nil, err
	}
	return user, nil
}

// UserByName returns the user with the name, ignoring case, and their password hash.
func (s *Store) UserByName(ctx context.Context, name string) (user *User, passwordHash string, err error) {
	user = &User{}
	err = s.db.QueryRowContext(ctx, "SELECT id, name, role, password_hash FROM users WHERE name_key = ?",
		nameKey(name)).Scan(&user.ID, &user.Name, &user.Role, &passwordHash)
	if err != nil {
		return nil, "", notFound(err)
	}
	return user, passwordHash, nil
}

// Users returns all users, by name.
func (s *Store) Users(ctx context.Context) ([]*User, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, name, role FROM users ORDER BY name_key")
	if err != nil {
		return nil, err
	}
	defer rows.Close() //nolint:errcheck // rows.Err reports what matters
	users := []*User{}
	for rows.Next() {
		var user User
		if err = rows.Scan(&user.ID, &user.Name, &user.Role); err != nil {
			return nil, err
		}
		users = append(users, &user)
	}
	return users, rows.Err()
}

// SetPassword changes the user's password and ends all of their sessions but the one with keepToken, if any.
func (s *Store) SetPassword(ctx context.Context, userID int64, passwordHash, keepToken string) error {
	return s.update(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, "UPDATE users SET password_hash = ? WHERE id = ?", passwordHash, userID)
		if err = requireRow(result, err); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?", userID,
			hashToken(keepToken))
		return err
	})
}

func hashToken(token string) []byte {
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}

// CreateSession logs the user in and returns the session's token, of which only a hash is stored.
func (s *Store) CreateSession(ctx context.Context, userID int64) (string, error) {
	now := s.now()
	if _, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE expires <= ?", now.Unix()); err != nil {
		return "", err
	}
	token := rand.Text()
	_, err := s.db.ExecContext(ctx, "INSERT INTO sessions (token_hash, user_id, expires) VALUES (?, ?, ?)",
		hashToken(token), userID, now.Add(SessionDuration).Unix())
	return token, err
}

// SessionUser returns the user the token logs in, or ErrNotFound if it is unknown or has expired.
func (s *Store) SessionUser(ctx context.Context, token string) (*User, error) {
	var user User
	err := s.db.QueryRowContext(ctx, `SELECT u.id, u.name, u.role FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires > ?`, hashToken(token), s.now().Unix()).
		Scan(&user.ID, &user.Name, &user.Role)
	if err != nil {
		return nil, notFound(err)
	}
	return &user, nil
}

// DeleteSession logs the token out.
func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash = ?", hashToken(token))
	return err
}

// AddCharacter stores a character file and returns its ID. If the owner already has a character that was added with the
// key, it returns that one's instead. The key can be empty.
func (s *Store) AddCharacter(ctx context.Context, ownerID int64, kind Kind, key, name, points string, data []byte,
) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `INSERT INTO characters (owner_id, kind, creation_key, name, points, updated, data)
		VALUES (?, ?, nullif(?, ''), ?, ?, ?, ?)
		ON CONFLICT (owner_id, creation_key) DO UPDATE SET creation_key = excluded.creation_key RETURNING id`,
		ownerID, kind, key, name, points, s.now().UnixMilli(), data).Scan(&id)
	return id, err
}

const characterQuery = `SELECT c.id, c.owner_id, u.name, c.name, c.points, c.updated, c.version, c.kind, c.shared,
	EXISTS (SELECT 1 FROM revisions r WHERE r.character_id = c.id AND r.position < c.position),
	EXISTS (SELECT 1 FROM revisions r WHERE r.character_id = c.id AND r.position > c.position)
	FROM characters c JOIN users u ON u.id = c.owner_id `

func scanCharacter(scan func(dest ...any) error) (*Character, error) {
	var c Character
	var updated int64
	if err := scan(&c.ID, &c.OwnerID, &c.OwnerName, &c.Name, &c.Points, &updated, &c.Version, &c.Kind,
		&c.Shared, &c.CanUndo, &c.CanRedo); err != nil {
		return nil, err
	}
	c.UpdatedAt = time.UnixMilli(updated).UTC()
	return &c, nil
}

// Characters returns the characters of the owner, or everyone's if ownerID is 0, the last updated first.
func (s *Store) Characters(ctx context.Context, ownerID int64) ([]*Character, error) {
	return s.list(ctx, "WHERE c.kind = 'character' AND (?1 = 0 OR c.owner_id = ?1)", ownerID)
}

// Loot returns all loot, or only what is shared, the last updated first.
func (s *Store) Loot(ctx context.Context, sharedOnly bool) ([]*Character, error) {
	return s.list(ctx, "WHERE c.kind = 'loot' AND c.shared >= ?", sharedOnly)
}

// SetShared changes whether all players can see the loot.
func (s *Store) SetShared(ctx context.Context, id int64, shared bool) error {
	return requireRow(s.db.ExecContext(ctx, "UPDATE characters SET shared = ? WHERE id = ? AND kind = 'loot'", shared, id))
}

func (s *Store) list(ctx context.Context, where string, args ...any) ([]*Character, error) {
	rows, err := s.db.QueryContext(ctx, characterQuery+where+" ORDER BY c.updated DESC, c.id DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close() //nolint:errcheck // rows.Err reports what matters
	list := []*Character{}
	for rows.Next() {
		var c *Character
		if c, err = scanCharacter(rows.Scan); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

// Character returns the character with the ID.
func (s *Store) Character(ctx context.Context, id int64) (*Character, error) {
	c, err := scanCharacter(s.db.QueryRowContext(ctx, characterQuery+"WHERE c.id = ?", id).Scan)
	return c, notFound(err)
}

// CharacterFile returns the character's file, exactly as it was stored.
func (s *Store) CharacterFile(ctx context.Context, id int64) (*File, error) {
	var f File
	err := s.db.QueryRowContext(ctx, "SELECT data, version FROM characters WHERE id = ?", id).Scan(&f.Data, &f.Version)
	if err != nil {
		return nil, notFound(err)
	}
	return &f, nil
}

// DeleteCharacter deletes the character.
func (s *Store) DeleteCharacter(ctx context.Context, id int64) error {
	return requireRow(s.db.ExecContext(ctx, "DELETE FROM characters WHERE id = ?", id))
}

func requireRow(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
