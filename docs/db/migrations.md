# Migration guardrails

Read this before you write a migration. For how a migration reaches staging and production, see [Releases with a migration](../deploy.md#releases-with-a-migration).

Staging and production share one database server, and a migration changes live data. Going back to the old app version takes seconds. Getting deleted data back takes a restore. These rules keep you out of the second case.

## Rules

1. **Keep the live version working.** The version that is live now must work on the database after your migration. It keeps serving users until the new version takes over, and you go back to it if the new version is broken.
2. **Make one risky change per migration file.** goose runs each file in one transaction. If a statement fails, the whole file is undone. A small file is easier to review and to fix.
3. **Put each destructive change in its own pull request.** Don't mix it with new tables, new columns or code. Release one destructive change at a time, and check the app before the next one.
4. **Limit the wait for a lock.** The deploy gives a migration three seconds to get a busy table. Don't raise this limit without a reason. See [Locks](#locks).
5. **Don't change a migration that has run on staging or production.** Add a new one. A migration that failed is different. See [If a migration fails](#if-a-migration-fails).
6. **Don't put column values in a `RAISE` message.** The deploy log is public, and the value can be personal data.

## Destructive changes

A change is destructive if it loses data that a new migration can't bring back:

- `DROP TABLE` or `DROP COLUMN`
- `DELETE` or `TRUNCATE`
- `UPDATE` that overwrites values
- a column type change that shortens or rounds values

A `Down` section doesn't bring the data back. It creates an empty column again. The deploy never runs `Down`.

Before you merge a destructive migration, check all of these:

- The code that stopped using the data is live in production, and you no longer need to go back to a version that uses it.
- You ran the migration on staging and checked the app there.
- You counted the affected rows in production, and the pull request states the number you expect.
- The pull request says how to get the data back. The deploy makes a backup first, but a restore onto the live server replaces both databases. Restore the backup to a new Cloud SQL instance, and copy back only the data you need.
- It isn't event day.

## How to make common changes

| Change | Safe way |
|---|---|
| Add a table, or a column that can be `NULL` | One migration, in the same pull request as the code that uses it |
| Add a `NOT NULL` column | Give it a fixed default, for example `DEFAULT 0`. Without a default, the migration fails if the table has rows, and the live version can't insert new ones |
| Rename a table or column | Don't rename it. The live version still uses the old name. Follow [Replace a column](#replace-a-column) |
| Change a column type | Follow [Replace a column](#replace-a-column). Exception: making a `varchar` longer is safe in one migration |
| Drop a table or column | First release the code that stops using it. Drop it in a later release |
| Add a rule to existing data, such as `UNIQUE`, `CHECK`, `NOT NULL` or a foreign key | First release code that always follows the rule, because the live version may still write rows that break it. Add the rule in a later release. The migration fails if an existing row breaks the rule, so fix the old rows first. On a table with millions of rows, add a `CHECK` or a foreign key with `NOT VALID`, then run `VALIDATE CONSTRAINT` in a later file |
| Add an index | A normal `CREATE INDEX` blocks writes to the table until it finishes. That is fine for thousands of rows. For a table with millions of rows, build it without blocking writes. Follow [Add an index to a large table](#add-an-index-to-a-large-table) |
| Add an enum value | Add it in one migration file and use it in a later one. PostgreSQL refuses to use a new value in the same transaction. Release code that can read the value before anything writes it |
| Update many rows | Use a separate migration file, so the table change doesn't hold its lock during the update |

### Replace a column

To rename a column, change its type or merge two columns into one, use four releases. After each one, you can still go back to the version before it.

1. **Add.** Add the new column with a migration. Release code that writes to both columns and still reads the old one.
2. **Switch.** Copy the old values into the new column with a migration. Release code that reads the new column and still writes to both.
3. **Stop.** Release code that uses only the new column. In every query on this table, list the columns instead of `*`, and leave the old column out. sqlc turns `*` into a list that still has the old column.
4. **Drop.** Drop the old column in its own pull request.

If the old column is `NOT NULL` without a default, give it a default in the migration of step 3. Otherwise, new rows fail.

### Add an index to a large table

`CREATE INDEX CONCURRENTLY` can't run in a transaction, so goose can't undo it. If it fails, it leaves a broken index with the same name, and the next try fails too. Start the file with a `DROP`, so that you can run it again:

```sql
-- +goose NO TRANSACTION
-- +goose Up
DROP INDEX CONCURRENTLY IF EXISTS scans_created_at_idx;
CREATE INDEX CONCURRENTLY scans_created_at_idx ON scans (created_at);
```

Add only a `Down` section after it.

## Locks

`ALTER TABLE` and `DROP` must wait for every open transaction that has used the table. While they wait, every new query on the table waits behind them, including normal reads. One slow transaction can then stall the API.

The deploy sets `lock_timeout` to three seconds for every migration. If the table is still busy after that, the migration fails and changes nothing. To try again, see [Run it again](#run-it-again). `make migrate` on your computer has no limit.

The timeout limits only the wait for the lock. It doesn't limit how long the change itself takes. These changes rewrite the whole table and block it until they finish: most type changes, for example `integer` to `bigint`, and a new column with a random default, for example `DEFAULT uuidv7()`.

## If a migration fails

goose undoes the failed file and stops. Files before it stay applied. Files after it don't run. The live version keeps running.

- **It failed on staging:** fix that same file with a new pull request. The merge starts a new deploy, which runs the file again. Don't add a second file to repair it, because goose stops at the broken file first.
- **It ran on staging but failed on production:** don't edit the file. The production data is the likely cause. Find the rows that break it, agree on a fix with the team, then [run it again](#run-it-again).
- **The error is hidden and has an `SQLSTATE` that starts with `22`:** a value in the table doesn't fit the change. The log hides it, because this repository is public and the value can be personal data. Query the table to find the row.
- **The error is `lock timeout`:** nothing is wrong with the file. [Run it again](#run-it-again) when the API is quieter.
- **The file has `-- +goose NO TRANSACTION`:** goose can't undo it. If the file follows [Add an index to a large table](#add-an-index-to-a-large-table), run it again. Otherwise, check what the file left behind first.

### Run it again

Open the failed run in **Actions**, and check whether the same branch has a newer deploy, even one that is still waiting:

- **No newer deploy:** click **Re-run failed jobs**.
- **A newer deploy exists:** don't re-run the old one. A re-run deploys the old commit, so it puts old code back. Open **Deploy staging** or **Deploy production**, and click **Run workflow** on `development` or `main`.

### Repair wrong data

If a migration succeeded but changed the wrong data, don't restore the backup onto the live server. Restore it to a new instance, and copy the data back.

## Pull request checklist

Copy this into the description of every pull request that has a migration:

```markdown
- [ ] The live version works on the database after this migration
- [ ] The migration has one risky change
- [ ] A destructive change is alone in this pull request, and the code that used the data is gone from production
- [ ] If it changes or deletes data: expected row count, and how to get the data back
```
