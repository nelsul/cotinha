#!/bin/sh
# Runs the API against the local Postgres and SeaweedFS S3 (docker compose -f docker-compose.dev.yml up -d)
# and the local account service (docker compose -f accounts.dev.yml up -d --build), which handles
# login, profiles and friends. Login codes are printed in the account service's logs:
#   docker compose -f accounts.dev.yml logs -f accounts
cd "$(dirname "$0")/api"
export DATABASE_URL=postgres://cotinha:cotinha@127.0.0.1:5434/cotinha
export S3_ENDPOINT=127.0.0.1:8333 S3_ACCESS_KEY=cotinha S3_SECRET_KEY=cotinha-dev-secret
export S3_BUCKET=cotinha S3_USE_SSL=false S3_REGION=us-east-1 S3_CREATE_BUCKET=true
export ACCOUNTS_INTERNAL_URL=http://127.0.0.1:8093 ACCOUNTS_TOKEN=dev-internal-token
export ADDR=127.0.0.1:8080 INTERNAL_ADDR=127.0.0.1:8081 PUBLIC_URL=http://localhost:5173
exec go run .
