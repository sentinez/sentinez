// Copyright 2025 Sentinéz Labs.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package query

import (
	"fmt"
	"strings"
)

// Table a table to create: its id, creation and update time columns.
type Table struct {
	Name string
	// IdConstraint the constraint of the id: PRIMARY KEY, NOT NULL.
	IdConstraint string
	// CreatedAt and UpdatedAt the names of the time columns.
	CreatedAt string
	UpdatedAt string
}

// CreateTable creates t, when missing.
func CreateTable(t Table) string {
	return fmt.Sprintf(`
		CREATE TABLE IF NOT EXISTS %s (
			id TEXT %s,
			%s TIMESTAMPTZ NOT NULL DEFAULT (now() AT TIME ZONE 'UTC'),
			%s TIMESTAMPTZ NOT NULL DEFAULT (now() AT TIME ZONE 'UTC')
		)
	`, t.Name, t.IdConstraint, t.CreatedAt, t.UpdatedAt)
}

// AddColumn adds column, of sqlType, to table, when missing.
func AddColumn(table, column, sqlType string) string {
	return fmt.Sprintf(`
		ALTER TABLE %s
		ADD COLUMN IF NOT EXISTS %s %s
	`, table, column, sqlType)
}

// Index an index to create.
type Index struct {
	Name  string
	Table string
	// Method the access method: BTREE, GIN.
	Method  string
	Columns []string
	Unique  bool
	// Where the predicate of a partial index, all the rows when empty.
	Where string
}

// CreateIndex creates i, when missing.
func CreateIndex(i Index) string {
	create := "CREATE INDEX"
	if i.Unique {
		create = "CREATE UNIQUE INDEX"
	}

	var where string
	if i.Where != "" {
		where = "WHERE " + i.Where
	}

	return fmt.Sprintf(`
		%s IF NOT EXISTS %s
		ON %s USING %s (%s) %s
	`, create, i.Name, i.Table, i.Method, strings.Join(i.Columns, ", "), where)
}

// CreateNotifyFunction creates the trigger function named function: it
// notifies the channel of its first argument of the change of a row, as JSON.
func CreateNotifyFunction(function string) string {
	return fmt.Sprintf(`
		CREATE OR REPLACE FUNCTION %s() RETURNS trigger
		LANGUAGE plpgsql AS $$
		BEGIN
			PERFORM pg_notify(TG_ARGV[0], json_build_object(
				't', TG_TABLE_NAME,
				'op', TG_OP,
				'id', CASE WHEN TG_OP = 'DELETE' THEN OLD.id ELSE NEW.id END
			)::text);
			RETURN NULL;
		END $$
	`, function)
}

// LockTransaction makes the transactions that lock name run one at a time,
// each until it ends.
func LockTransaction(name string) string {
	return fmt.Sprintf(`SELECT pg_advisory_xact_lock(hashtext('%s'))`, name)
}

// DropTrigger drops trigger of table, if it exists.
func DropTrigger(trigger, table string) string {
	return fmt.Sprintf(`DROP TRIGGER IF EXISTS %s ON %s`, trigger, table)
}

// NotifyTrigger a trigger notifying Channel of the changes of Table, by
// Function (see CreateNotifyFunction).
type NotifyTrigger struct {
	Name     string
	Table    string
	Function string
	Channel  string
}

// CreateNotifyTrigger creates t, run after each change of a row.
func CreateNotifyTrigger(t NotifyTrigger) string {
	return fmt.Sprintf(`
		CREATE TRIGGER %s
		AFTER INSERT OR UPDATE OR DELETE ON %s
		FOR EACH ROW EXECUTE FUNCTION %s('%s')
	`, t.Name, t.Table, t.Function, t.Channel)
}

// Listen listens to channel.
func Listen(channel string) string {
	return fmt.Sprintf(`LISTEN %s`, channel)
}

// RelationExists selects whether the relation named by its argument $1
// exists.
func RelationExists() string {
	return `SELECT to_regclass($1) IS NOT NULL`
}
