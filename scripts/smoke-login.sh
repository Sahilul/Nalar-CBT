#!/bin/sh
# Smoke test alur login (dipakai manual di container tools).
# Pakai: ADMIN_PASSWORD=<password admin> scripts/smoke-login.sh
set -e
: "${ADMIN_PASSWORD:?isi dengan password admin}"
J=/tmp/cj.txt
rm -f "$J"

CSRF=$(curl -s -c "$J" http://localhost:9989/dapur | grep -o 'name="_csrf" value="[^"]*"' | sed 's/.*value="//;s/"//')
echo "csrf=${CSRF}"

echo "--- login salah ---"
curl -s -b "$J" -c "$J" -o /dev/null -w "status=%{http_code}\n" \
  -d "_csrf=$CSRF&username=admin&password=salah" http://localhost:9989/dapur

echo "--- login benar ---"
curl -s -b "$J" -c "$J" -o /dev/null -w "status=%{http_code} loc=%{redirect_url}\n" \
  -d "_csrf=$CSRF&username=admin&password=$ADMIN_PASSWORD" http://localhost:9989/dapur

echo "--- /dapur dengan sesi ---"
curl -s -b "$J" -o /dev/null -w "adm=%{http_code}\n" http://localhost:9989/dapur/

echo "--- /dapur tanpa sesi ---"
curl -s -o /dev/null -w "anon=%{http_code} loc=%{redirect_url}\n" http://localhost:9989/dapur/

echo "--- brute force (6x salah) ---"
for i in 1 2 3 4 5 6; do
  CSRF2=$(curl -s -c "$J" http://localhost:9989/dapur | grep -o 'name="_csrf" value="[^"]*"' | sed 's/.*value="//;s/"//')
  curl -s -b "$J" -c "$J" -o /dev/null -w "attempt$i=%{http_code}\n" \
    -d "_csrf=$CSRF2&username=admin&password=salah" http://localhost:9989/dapur
done
