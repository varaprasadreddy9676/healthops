#!/usr/bin/env bash
set -euo pipefail

: "${MONGO_INITDB_ROOT_USERNAME:?MONGO_INITDB_ROOT_USERNAME is required}"
: "${MONGO_INITDB_ROOT_PASSWORD:?MONGO_INITDB_ROOT_PASSWORD is required}"
: "${MONGO_INITDB_DATABASE:?MONGO_INITDB_DATABASE is required}"
: "${MONGODB_APP_USER:?MONGODB_APP_USER is required}"
: "${MONGODB_APP_PASSWORD:?MONGODB_APP_PASSWORD is required}"

mongosh --quiet \
  --username "$MONGO_INITDB_ROOT_USERNAME" \
  --password "$MONGO_INITDB_ROOT_PASSWORD" \
  --authenticationDatabase admin \
  "$MONGO_INITDB_DATABASE" <<'JS'
const dbName = process.env.MONGO_INITDB_DATABASE;
const appUser = process.env.MONGODB_APP_USER;
const appPassword = process.env.MONGODB_APP_PASSWORD;

const appDb = db.getSiblingDB(dbName);
if (!appDb.getUser(appUser)) {
  appDb.createUser({
    user: appUser,
    pwd: appPassword,
    roles: [{ role: "readWrite", db: dbName }]
  });
  print(`created HealthOps MongoDB app user '${appUser}' on database '${dbName}'`);
} else {
  print(`HealthOps MongoDB app user '${appUser}' already exists`);
}
JS
