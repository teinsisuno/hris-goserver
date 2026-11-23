#!/usr/bin/env bash
# Reset the Go database to a pristine copy of production data.
# Use before a demo or after write-tests have dirtied hris_go.
set -euo pipefail

MYSQL_BIN="${MYSQL_BIN:-/c/laragon/bin/mysql/mysql-8.4.9-winx64/bin}"
SRC="${SRC_DB:-kusmajalengka}"
DST="${DST_DB:-hris_go}"

export PATH="$MYSQL_BIN:$PATH"

echo "copying $SRC -> $DST"
mysql -u root -e "DROP DATABASE IF EXISTS \`$DST\`; CREATE DATABASE \`$DST\` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;"
mysqldump -u root --single-transaction --quick --routines --triggers "$SRC" | mysql -u root "$DST"
mysql -u root -N -e "SELECT CONCAT('tables: ', COUNT(*)) FROM information_schema.tables WHERE table_schema='$DST';"
echo "done"
