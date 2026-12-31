# Deploy and migrations

The API runs on Cloud Run with Cloud SQL (PostgreSQL 18). GitHub Actions does all deploys and migrations. Nobody deploys by hand.

There are two environments, each with its own Cloud Run service and database:

| Environment | Branch | Cloud Run service | Database |
|---|---|---|---|
| `staging` | `development` | `imf-backend-staging` | `imf_staging` |
| `production` | `main` | `imf-backend-prod` | `imf_prod` |

Both databases live on one Cloud SQL instance.

## How a release works

1. **Staging.** Merge the pull request into `development`. The push deploys to staging.
2. **Production.** Merge `development` into `main` with a pull request. The push starts **Deploy production**. The tests run first. Then the deploy waits until an admin approves it. See [Approve a production run](#approve-a-production-run).

If the release has a new migration, follow [Releases with a migration](#releases-with-a-migration) instead.

A deploy runs the tests, builds the image, and starts the new version with no traffic. Cloud Run checks that the new version starts. Traffic moves only if that check passes. If the check fails, traffic stays on the old version. See [Deploy health check](#deploy-health-check).

To roll back a bad deploy, open the Cloud Run console, go to the service, and send 100% of traffic to the previous revision. Then fix the code with a new pull request.

### Releases with a migration

The **Migrate** workflow reads the migration files from `development` for staging and from `main` for production. So you must merge a migration before you can run it. A merge also starts a deploy, and the deploy can finish before Migrate does.

**One pull request is fine** when the app works both with and without the migration, for example when the migration only adds or drops an index. Merge it into `development` and run **Migrate** for `staging`. Then merge `development` into `main` and run **Migrate** for `production`.

**Use two pull requests** when the code needs a new table or column. Otherwise, requests that use it fail until Migrate finishes. Take the migration through both environments before the code:

1. Merge a pull request with only the migration and its docs into `development`. Leave `internal/db` out. sqlc turns `*` in a query into a list of columns, so the app would ask for a new column before it exists.
2. Run **Migrate** for `staging`.
3. Merge `development` into `main`.
4. Run **Migrate** for `production`.
5. Run `make sqlc`, then merge the pull request with the code and `internal/db` into `development`. Check staging.
6. Merge `development` into `main`.

Read [Migration guardrails](db/migrations.md) before you write the migration. Two rules matter most for the order above:

- The live code must keep working after the migration. For example, give a new `NOT NULL` column a default. Without one, the migration fails if the table has rows, and the live code can't insert new ones.
- Don't merge the code into `development` before step 4. The next merge into `main` would release it together with the migration.

To remove a table or column, reverse the order: release the code that stops using it to both environments, then the migration. A query with `*` still uses every column, so list its columns first.

You start **Migrate** by hand. Choose `staging` or `production` and type `MIGRATE_STAGING` or `MIGRATE_PRODUCTION`. It makes a Cloud SQL backup, then runs `goose up` through the Cloud SQL Auth Proxy. The environment branch rules allow staging only from `development` and production only from `main`. For `production`, an admin must also approve the run.

## First deploy

Do these steps in this order. GitHub only lets you run a manual workflow after the file exists on the default branch `main`.

1. Merge the pull request into `development`. Staging deploys. Its database is still empty, so this is expected.
2. Open and merge a pull request from `development` to `main`. **Deploy production** starts. Approve it. Its database is still empty, so this is expected too. Endpoints that use tables fail until Migrate runs.
3. Run **Migrate** with target `staging` on branch `development`.
4. Run **Migrate** with target `production` on branch `main`.

## Workflows

| File | Trigger | What it does |
|---|---|---|
| `pr-checks.yml` | pull request to `development` or `main`, and called by the deploy workflows | `go vet`, `go test` (the tests apply every migration) |
| `deploy-staging.yml` | push to `development`, or manual | Run checks, then call `deploy.yml` for `staging` |
| `deploy-production.yml` | push to `main`, or manual | Run checks, then call `deploy.yml` for `production` |
| `deploy.yml` | called by the two files above | Build, push the image, deploy a candidate with a startup check, move traffic |
| `migrate.yml` | manual, choose `staging` or `production` | Backup, then `goose up` |

Each deploy workflow has its own concurrency group. A running deploy is never cancelled. New runs wait. GitHub keeps only the newest waiting run in a group and cancels the older waiting ones. Migrate uses one group for both targets, because the Cloud SQL instance is shared.

`deploy.yml` fails if the Cloud Run service does not exist. Create services in the console. The workflow never creates them.

`deploy.yml` changes only the image. It does not set environment variables, the service account, scaling, memory, public access, ingress or the Cloud SQL connection. All of that comes from the Cloud Run console.

## Images

The image is `<region>-docker.pkg.dev/<project>/<repository>/imf-backend`. A deploy pushes the image with the commit sha as tag. After traffic moves to the new version, the deploy adds the tag `staging-latest` or `prod-latest` to that same image. After a normal deploy, the latest tag points at the live image. A console rollback does not move it. If the tag step fails, the tag stays on the older image.

Cloud Run imports a copy of the image at deploy. It keeps the copy while a revision serves traffic. It does not pull the image from Artifact Registry again when it starts a new instance. So the live service keeps running even if the image is deleted from Artifact Registry. The `*-latest` tag protects the last deployed image from the cleanup policy, so you can redeploy it. Rollback targets are protected only by `keep-recent`. Google does not say that Cloud Run keeps the image copy of a revision with no traffic, so a rollback to a revision whose image is gone from Artifact Registry may fail.

The cleanup policy of the repository (`GAR_REPOSITORY`, `imf` in this setup, mode Delete artifacts) has three rules:

| Name | Type | Setting |
|---|---|---|
| `delete-old` | Conditional delete | Tag state Any, older than 14d |
| `keep-recent` | Keep most recent versions | Keep count 10, no package prefix |
| `keep-live` | Conditional keep | Tag state Tagged, tag prefixes `staging-latest`, `prod-latest` |

A keep policy wins over a delete policy. Staging and production share the package `imf-backend`, so the 10 recent versions are counted across both environments. Before many deploys in a short time (for example before the event), raise the keep count to 20.

Do not rename the `staging-latest` and `prod-latest` tags.

## Deploy health check

The workflow deploys with `--deploy-health-check`. Cloud Run starts one instance of the new revision and waits for it to pass its startup probe. The service uses the default TCP startup probe, so the probe passes when the container opens its port. If the instance doesn't pass, the deploy fails, the new revision gets no traffic, and the workflow stops.

The app opens its port only after it loads its config and reaches the database. If either step fails, the process exits with an error. The deploy check depends on this order in `cmd/api/main.go`, so keep it: don't open the port earlier.

The check doesn't call `/readyz` or any other endpoint.

## Candidate URL

The deploy starts the new version with the Cloud Run tag `candidate` and no traffic. The workflow reads the new revision name from the service traffic list and moves traffic to that revision name.

The tag has its own URL, for example `https://candidate---<service host>`. The workflow doesn't call it.

Both services use the ingress setting **Internal** with **Allow traffic from external Application Load Balancers**. Their `run.app` addresses, including the candidate URLs, don't answer from the internet. So you can't open a version that has no traffic in your browser. A deploy doesn't change this setting.

## GitHub environment settings

Set these in the GitHub environments `staging` and `production`. Both environments use the same names and different values.

| Name | Kind | Used by | What it is |
|---|---|---|---|
| `GCP_WORKLOAD_IDENTITY_PROVIDER` | secret | deploy, migrate | Workload Identity Federation provider |
| `GCP_SERVICE_ACCOUNT` | secret | deploy, migrate | Service account the workflows act as |
| `DATABASE_URL` | secret | migrate | Connection URL to `127.0.0.1:5432` (the Cloud SQL Auth Proxy), for the database of this environment |
| `GCP_PROJECT_ID` | var | deploy, migrate | Google Cloud project |
| `GCP_REGION` | var | deploy | Cloud Run and Artifact Registry region |
| `GAR_REPOSITORY` | var | deploy | Artifact Registry repository |
| `CLOUD_SQL_CONNECTION_NAME` | var | migrate | `project:region:instance` |
| `CLOUD_SQL_INSTANCE_NAME` | var | migrate | Instance name, for backups |
| `CLOUD_RUN_SERVICE` | var | deploy | Cloud Run service name of this environment |

No other variable is used.

Environment rules:

- `staging`: deployment branch `development`.
- `production`: deployment branch `main`, and **Required reviewers** with the six repository admins. One approval is enough, and you can approve your own run. The rule applies to **Deploy production** and to **Migrate** for `production`. GitHub allows at most six reviewers. On the free plan, this rule works only while the repository is public.

### Approve a production run

1. In the repository on GitHub, open **Actions** and select the waiting run.
2. Click **Review deployments**.
3. Select **production**, then click **Approve and deploy** or **Reject**.

Reject a run that you don't want to release. A waiting run can hold back newer production deploys, and it expires only after 30 days.

## Branch rules

Two rulesets protect the branches. Nobody can bypass them, including admins. To change them, open **Settings** > **Rules** > **Rulesets**.

| Branch | Rules |
|---|---|
| `main` | Changes need a pull request. No approval is needed. No force push. Nobody can delete the branch |
| `development` | No force push. Nobody can delete the branch. Direct pushes are allowed |

GitHub doesn't block a merge into `main` when the tests fail. **Deploy production** runs the tests again and stops before the deploy if they fail.

## Google Cloud setup

One project, one region (`asia-southeast1`). All of this is created by hand in the console. Nothing here is managed by the workflows.

- **Artifact Registry:** one Docker repository (its name is `GAR_REPOSITORY`). The cleanup policy is described in the Images section.
- **Cloud SQL:** one PostgreSQL 18 instance, `imf-db` (Enterprise edition, `db-f1-micro`), with two databases, `imf_staging` and `imf_prod`. Each database has its own user, and that user owns the database. The connection limit is shared by both databases. See [Connection budget](#connection-budget).
- **Service accounts:**
  - `github-deployer`: Cloud Run Admin, Artifact Registry Writer, Cloud SQL Editor, Cloud SQL Client, and Service Account User on `api-runtime`.
  - `github-deployer` also has the custom role `Artifact Registry Tag Mover`, which has one permission: `artifactregistry.tags.delete`. It is granted on the Artifact Registry repository only. Artifact Registry Writer cannot move an existing tag, and moving one needs this permission.
  - `api-runtime`: Cloud SQL Client. The Cloud Run services run as this account.
- **Workload Identity Federation:** pool `github`, provider `github-actions`, restricted to this repository. `github-deployer` is the account the workflows act as.
- **Cloud Run:** two services, `imf-backend-staging` and `imf-backend-prod`. All runtime config is set by hand in the console and is the source of truth: environment variables, service account, Cloud SQL connection, min and max instances, memory and public access. There is no Secret Manager.
  - Staging uses `APP_ENV=dev`. Production uses `APP_ENV=prod`.
  - Staging needs a real `SESSION_SECRET` and every other value too. With `APP_ENV=dev` the app does not check them. It falls back to a public dev secret and to localhost, and it starts without any error.
  - `DATABASE_URL` in Cloud Run uses the Cloud SQL socket: `postgres://USER:PASS@/DB?host=/cloudsql/CONNECTION_NAME&pool_max_conns=N`. Production uses `pool_max_conns=3` and staging uses `pool_max_conns=2`. If you replace `DATABASE_URL`, for example to change the password, keep `pool_max_conns` in the new URL.
  - Max instances: 3 for production, 1 for staging. Min instances: 0 for both. Production has startup CPU boost on.
  - Staging is used only during development. Keep traffic off staging during the event, because it shares the database with production.
  - `DATABASE_URL` in the GitHub environment (for Migrate) uses the proxy: `postgres://USER:PASS@127.0.0.1:5432/DB?sslmode=disable`. Migrate fails if `DB` is not `imf_staging` (staging) or `imf_prod` (production).
  - Each service also needs `DATABASE_URL`, `SESSION_SECRET` (at least 32 characters, for example `openssl rand -base64 48`), `FRONTEND_URL` and the `GOOGLE_*` values (see `.env.example`). `FRONTEND_URL` and the Google values are required in prod.
  - The container listens on port 8080, the Cloud Run default. Do not change the port in the console.
  - After the first deploy, traffic is pinned to a revision. When you edit config in the Cloud Run console, keep "Serve this revision immediately" ticked. If you untick it, the new revision gets no traffic.
  - Changing `SESSION_SECRET` signs everyone out.
  - Allowed origins are fixed in code, so there is no `CORS_ORIGINS` variable. If a service still has it, remove it in the Cloud Run console. See [Allowed origins](architecture.md#allowed-origins).
  - Staging sets `GOOGLE_REDIRECT_URL` to an `https` URL, so its cookies are `Secure` with `SameSite=None`. Staging accepts requests from `localhost`, from subdomains of `intaniamusicfest.intania.org`, and from `https://imf-frontend-opal.vercel.app`. Production keeps `SameSite=Lax`.
  - Staging login goes only through the Vercel staging frontend, `https://imf-frontend-opal.vercel.app`. It proxies `/v1/*` to staging, so set staging `FRONTEND_URL` to `https://imf-frontend-opal.vercel.app` and `GOOGLE_REDIRECT_URL` to `https://imf-frontend-opal.vercel.app/v1/auth/callback/google`, and add that redirect URI to the Google OAuth client. A frontend on `localhost` can't log in against staging: the login starts on the staging API host, but Google returns to the Vercel host, which doesn't have the `imf_oauth` cookie. For local work, run the backend locally (`make dev`).

## Shared instance warning

Staging and production share one Cloud SQL instance. A backup restore replaces the whole instance. It rolls back **both** databases.

- The Migrate workflow makes a backup before every migration, for staging and for production.
- If a **staging** migration fails, the log prints the backup id but no restore command. Don't restore it. Follow [If a migration fails](db/migrations.md#if-a-migration-fails).
- If a **production** migration fails, the log prints the restore command and a warning. That command replaces the live server: it also rolls back the staging database and loses data written since the backup. Don't start with it. Follow [If a migration fails](db/migrations.md#if-a-migration-fails).

## Connection budget

Both services and Migrate share the connection limit of `imf-db`. Check these numbers before you change max instances, `pool_max_conns` or the Cloud SQL tier.

| Use | Connections |
|---|---|
| `max_connections` (`db-f1-micro` default) | 25 |
| `superuser_reserved_connections` | -3 |
| `cloudsqladmin` (Cloud SQL's own connections) | -4 |
| Usable by the apps and tools | 18 |
| Production: 3 instances × `pool_max_conns=3` | 9 |
| Staging: 1 instance × `pool_max_conns=2` | 2 |
| Migrate and one `psql` session | 2 |
| Spare | 5 |

- The most a service can open is max instances × `pool_max_conns`. Without `pool_max_conns`, pgx uses the greater of 4 or the CPU count.
- Keep a few connections spare. During a deploy, old and new instances can hold connections at the same time, and `cloudsqladmin` can open more during backups or maintenance.
- When the limit is reached, new connections fail with `remaining connection slots are reserved`, and the request returns 500.
- To see what is open now, run `SELECT usename, datname, count(*) FROM pg_stat_activity GROUP BY 1, 2;`. Rows with no user are Postgres background processes and do not count.
- Changing the Cloud SQL machine type restarts the instance. Plan a few minutes of downtime, and do not do it on event day.

## Not done yet

- Old migration backups are not deleted automatically. Delete them by hand in Cloud SQL.
