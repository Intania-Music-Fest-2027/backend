# Deploy and migrations

The API runs on Cloud Run with Cloud SQL (PostgreSQL 18). GitHub Actions does all deploys and migrations. Nobody deploys by hand.

There are two environments, each with its own Cloud Run service and database:

| Environment | Branch | Cloud Run service | Database |
|---|---|---|---|
| `staging` | `development` | `imf-backend-staging` | `imf_staging` |
| `production` | `main` | `imf-backend-prod` | `imf_prod` |

Both databases live on one Cloud SQL instance.

## How a release works

1. **Migrate first (if the release has new migrations).** Run the **Migrate** workflow by hand. Choose `staging` or `production` and type `MIGRATE_STAGING` or `MIGRATE_PRODUCTION`. It makes a Cloud SQL backup, then runs `goose up` through the Cloud SQL Auth Proxy.
   - Staging runs only from `development`.
   - Production runs only from `main`, and needs approval from a required reviewer.
2. **Staging.** Merge the pull request into `development`. The push deploys to staging.
3. **Production.** Merge `development` into `main` with a pull request. The push starts **Deploy production**. A required reviewer approves it in GitHub, then it deploys.

A deploy runs the tests, builds the image, starts the new version with no traffic, checks `/readyz`, and moves traffic only if that check passes. If the check fails, traffic stays on the old version.

To roll back a bad deploy, open the Cloud Run console, go to the service, and send 100% of traffic to the previous revision. Then fix the code with a new pull request.

## Workflows

| File | Trigger | What it does |
|---|---|---|
| `pr-checks.yml` | pull request to `development` or `main`, and called by the deploy workflows | `go vet`, `goose validate`, `go test` |
| `deploy-staging.yml` | push to `development`, or manual | Run checks, then call `deploy.yml` for `staging` |
| `deploy-production.yml` | push to `main`, or manual | Run checks, then call `deploy.yml` for `production` (needs approval) |
| `deploy.yml` | called by the two files above | Build, push the image, deploy a candidate, check `/readyz`, move traffic |
| `migrate.yml` | manual, choose `staging` or `production` | Backup, then `goose up` |

Each deploy workflow has its own concurrency group. A running deploy is never cancelled. A new one waits.

`deploy.yml` fails if the Cloud Run service does not exist. Create services in the console. The workflow never creates them.

`deploy.yml` changes only the image. It does not set environment variables, the service account, scaling, memory, public access or the Cloud SQL connection. All of that comes from the Cloud Run console.

## Images

The image is `<region>-docker.pkg.dev/<project>/<repository>/imf-backend`. Each deploy pushes two tags:

- the commit sha
- `staging-latest` or `prod-latest`

The Artifact Registry cleanup policy keeps tags that start with `staging-latest` and `prod-latest`. Do not rename these tags.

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
- `production`: deployment branch `main`, and Required reviewers. The reviewers are the approval gate for production deploys and production migrations.

## Google Cloud setup

One project, one region (`asia-southeast1`). All of this is created by hand in the console. Nothing here is managed by the workflows.

- **Artifact Registry:** one Docker repository (its name is `GAR_REPOSITORY`). The cleanup policy keeps tags with the prefix `staging-latest` and `prod-latest`.
- **Cloud SQL:** one PostgreSQL 18 instance with two databases, `imf_staging` and `imf_prod`. Each database has its own user, and that user owns the database.
- **Service accounts:**
  - `github-deployer`: Cloud Run Admin, Artifact Registry Writer, Cloud SQL Editor, Cloud SQL Client, and Service Account User on `api-runtime`.
  - `api-runtime`: Cloud SQL Client. The Cloud Run services run as this account.
- **Workload Identity Federation:** pool `github`, provider `github-actions`, restricted to this repository. `github-deployer` is the account the workflows act as.
- **Cloud Run:** two services, `imf-backend-staging` and `imf-backend-prod`. All runtime config is set by hand in the console and is the source of truth: environment variables, service account, Cloud SQL connection, min and max instances, memory and public access. There is no Secret Manager.
  - Staging uses `APP_ENV=dev`. Production uses `APP_ENV=prod`.
  - Each service also needs `DATABASE_URL`, `SESSION_SECRET` (at least 32 characters, for example `openssl rand -base64 48`), `FRONTEND_URL`, `CORS_ORIGINS` and the `GOOGLE_*` values (see `.env.example`). `FRONTEND_URL` and the Google values are required in prod.
  - The container listens on port 8080, the Cloud Run default. Do not change the port in the console.
  - Changing `SESSION_SECRET` signs everyone out.

## Shared instance warning

Staging and production share one Cloud SQL instance. A backup restore replaces the whole instance. It rolls back **both** databases.

- The Migrate workflow makes a backup before every migration, for staging and for production.
- If a **staging** migration fails, the log prints the backup id but no restore command. Fix forward with a new migration.
- If a **production** migration fails, the log prints the restore command and a warning. A restore also rolls back the staging database and loses data written since the backup. Prefer fixing forward.

## Not done yet

- Old migration backups are not deleted automatically. Delete them by hand in Cloud SQL.
