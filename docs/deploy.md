# Deploy and migrations

The API runs on Cloud Run with Cloud SQL (PostgreSQL 18). GitHub Actions does all deploys and migrations.

## How a release works

1. **Migrate first (if the release has new migrations).** Run the **Migrate** workflow by hand. Choose `dev` or `prod` and type `MIGRATE_DEV` or `MIGRATE_PROD`. Prod runs only from `main`. It makes a Cloud SQL backup, then runs `goose up` through the Cloud SQL Auth Proxy. If it fails, the log prints the backup id and the restore command.
2. **Then deploy.**
   - **Dev:** a push to the `dev` branch deploys to dev.
   - **Prod:** run the **Deploy prod** workflow by hand on `main` and type `DEPLOY_PROD`.

A deploy runs the tests, builds the image, starts the new version with no traffic, checks `/readyz`, and moves traffic only if that check passes.

## Workflows

| File | Trigger | What it does |
|---|---|---|
| `pr-checks.yml` | pull request | `go vet`, `goose validate`, `go test` |
| `deploy-dev.yml` | push to `dev` | Test, build, deploy to dev |
| `deploy-prod.yml` | manual on `main`, type `DEPLOY_PROD` | Test, build, deploy to prod |
| `migrate.yml` | manual, choose `dev` or `prod` | Backup, then `goose up` |

## GitHub environment settings

Set these in the GitHub environments `dev` and `prod`.

| Name | Kind | Used by | What it is |
|---|---|---|---|
| `GCP_WORKLOAD_IDENTITY_PROVIDER` | secret | deploy, migrate | Workload Identity Federation provider |
| `GCP_SERVICE_ACCOUNT` | secret | deploy, migrate | Service account the workflows act as |
| `DATABASE_URL` | secret | migrate | Connection URL to `127.0.0.1:5432` (the Cloud SQL Auth Proxy) |
| `GCP_PROJECT_ID` | var | deploy, migrate | Google Cloud project |
| `GCP_REGION` | var | deploy | Cloud Run and Artifact Registry region |
| `GAR_REPOSITORY` | var | deploy | Artifact Registry repository |
| `CLOUD_RUN_SERVICE` | var | deploy | Cloud Run service name |
| `CLOUD_RUN_RUNTIME_SERVICE_ACCOUNT` | var | deploy | Service account of the running service |
| `CLOUD_SQL_CONNECTION_NAME` | var | deploy, migrate | `project:region:instance` |
| `CLOUD_SQL_INSTANCE_NAME` | var | migrate | Instance name, for backups |
| `CORS_ORIGINS` | var | deploy | Frontend origins, comma separated |
| `FRONTEND_URL` | var | deploy | Frontend base URL, used to build invite links (`{FRONTEND_URL}/web/register?ref=CODE`). Required in prod |
| `CLOUD_RUN_MIN_INSTANCES` | var, optional | deploy | Default: dev `0`, prod `0` |
| `CLOUD_RUN_MAX_INSTANCES` | var, optional | deploy | Default: dev `1`, prod `3` |
| `CLOUD_RUN_MEMORY` | var, optional | deploy | Default: dev uses the Cloud Run default, prod `512Mi` |

`DATABASE_URL` for the running service is set by hand in Secret Manager and linked in Cloud Run. The deploy workflows do not change it.

## Not done yet

- Old migration backups are not deleted automatically. Delete them by hand in Cloud SQL.
