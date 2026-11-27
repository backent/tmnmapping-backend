#!/usr/bin/env bash
# Local end-to-end test data for the quotation feature (2026-11-26).
#
# NOT for staging or production: it only talks to the local Docker database
# (tmn-local-postgres) and the local backend (http://localhost:8088). It assumes
# local_sales_assignment_terms.sql has been applied; every account signs in with the
# password written at the top of that file.
#
# What it does, safely re-runnable:
#   1. Gives local.hbc a job title and a signature, so Business Control can approve.
#   2. Prices "Paket Baru" (PAKET-BARU) at IDR 15,000,000 a week, so two packages
#      can be quoted.
#   3. Creates four scenario quotations through the API (skipped if they exist; their
#      Attention To starts with "E2E"):
#        S1  sales admin for Sales One: package placement + package bonus, submitted
#            and approved by Head of Sales  -> approved, printable with a signature
#        S2  sales admin for Sales Two: buildings, submitted and returned by Head of
#            Sales                          -> returned, for the sales admin to revise
#        S3  admin for Sales Two: package placement, draft
#        S4  sales admin for Freelance Fina: buildings at 68%, submitted
#                                           -> waiting on Head of BC
#
# Since 2026-11-27 each side (placement, bonus) is a list of lines, so every side below
# is sent as a JSON array. The API still reads a single object, as one line.
#
# Usage (backend must be running on :8088):
#   bash backend/database/seeds/local_quotation_e2e.sh
set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
API="${API:-http://localhost:8088}"
DB_CONTAINER="${DB_CONTAINER:-tmn-local-postgres}"
case "$API" in
  http://localhost:*|http://127.0.0.1:*) ;;
  *) echo "Refusing: API must be a localhost URL, got $API" >&2; exit 1 ;;
esac

PASSWORD="$(grep -o 'password: [A-Za-z0-9-]*' "$HERE/local_sales_assignment_terms.sql" | head -1 | cut -d' ' -f2)"
[ -n "$PASSWORD" ] || { echo "No password found in local_sales_assignment_terms.sql" >&2; exit 1; }

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

sql() { docker exec "$DB_CONTAINER" psql -U postgres -d tmn_backend -At -v ON_ERROR_STOP=1 -c "$1"; }
uid() { sql "SELECT id FROM users WHERE username = '$1'"; }

login() { # login <username>: writes a cookie jar for that user
  local code
  code="$(curl -s -o /dev/null -w '%{http_code}' -c "$WORK/$1.jar" -H 'Content-Type: application/json' \
    -d "{\"username\":\"$1\",\"password\":\"$PASSWORD\"}" "$API/login")"
  [ "$code" = 200 ] || { echo "Sign-in failed for $1 (HTTP $code)" >&2; exit 1; }
}

call() { # call <username> <method> <path> [json]: prints the response body, fails on non-2xx
  local user="$1" method="$2" path="$3" body="${4:-}" out code
  out="$WORK/resp.json"
  if [ -n "$body" ]; then
    code="$(curl -s -o "$out" -w '%{http_code}' -b "$WORK/$user.jar" -X "$method" \
      -H 'Content-Type: application/json' -d "$body" "$API$path")"
  else
    code="$(curl -s -o "$out" -w '%{http_code}' -b "$WORK/$user.jar" -X "$method" "$API$path")"
  fi
  case "$code" in 2*) cat "$out" ;; *) echo "$method $path as $user -> HTTP $code: $(cat "$out")" >&2; exit 1 ;; esac
}

json_field() { python3 -c "import sys,json; print(json.load(sys.stdin)['data']['$1'])"; }

echo "==> Checking the backend at $API"
curl -s -o /dev/null "$API/login" || { echo "Backend is not running on $API" >&2; exit 1; }

echo "==> Head of BC job title, Paket Baru price"
sql "UPDATE users SET job_title = 'Head of Business Control' WHERE username = 'local.hbc' AND COALESCE(job_title, '') = ''" >/dev/null
sql "UPDATE sales_packages SET price_idr_per_week = 15000000 WHERE package_code = 'PAKET-BARU' AND price_idr_per_week = 0" >/dev/null

for u in local.admin local.salesadmin local.hos; do login "$u"; done

HBC_ID="$(uid local.hbc)"
if [ -z "$(sql "SELECT signature_id FROM users WHERE id = $HBC_ID AND signature_id IS NOT NULL")" ]; then
  echo "==> Uploading a signature for local.hbc"
  # A generated scribble: enough for the document to print a signature image.
  cat > "$WORK/sig.go" <<'GO'
package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

func main() {
	img := image.NewNRGBA(image.Rect(0, 0, 360, 110))
	ink := color.NRGBA{20, 30, 90, 255}
	for x := 20; x < 340; x++ {
		t := float64(x) / 18
		y := 55 + 28*math.Sin(t)*math.Cos(t/3)
		for dy := -2; dy <= 2; dy++ {
			img.Set(x, int(y)+dy, ink)
		}
	}
	f, _ := os.Create(os.Args[1])
	defer f.Close()
	_ = png.Encode(f, img)
}
GO
  (cd "$WORK" && go run sig.go "$WORK/sig.png")
  code="$(curl -s -o "$WORK/resp.json" -w '%{http_code}' -b "$WORK/local.admin.jar" \
    -F "file=@$WORK/sig.png;type=image/png" "$API/users/$HBC_ID/signature")"
  case "$code" in 2*) ;; *) echo "Signature upload failed (HTTP $code): $(cat "$WORK/resp.json")" >&2; exit 1 ;; esac
fi

if [ "$(sql "SELECT COUNT(*) FROM quotations WHERE attention_to LIKE 'E2E%'")" != 0 ]; then
  echo "==> Scenario quotations already exist (Attention To starts with E2E); not creating them again"
  sql "SELECT quote_number || '  ' || status || '  ' || attention_to FROM quotations WHERE attention_to LIKE 'E2E%' ORDER BY id"
  exit 0
fi

SALES1="$(uid local.sales1)"; SALES2="$(uid local.sales2)"; FREELANCE="$(uid local.freelance)"
PKG_LOKAL="$(sql "SELECT id FROM sales_packages WHERE package_code = 'SP-LOCAL-1'")"
PKG_BARU="$(sql "SELECT id FROM sales_packages WHERE package_code = 'PAKET-BARU'")"
BRAND_A="$(sql "SELECT id FROM brands WHERE code = 'BR-A'")";  CUST_A="$(sql "SELECT customer_id FROM brands WHERE code = 'BR-A'")"
BRAND_D="$(sql "SELECT id FROM brands WHERE code = 'BR-D'")";  CUST_D="$(sql "SELECT customer_id FROM brands WHERE code = 'BR-D'")"
BRAND_E="$(sql "SELECT id FROM brands WHERE code = 'BR-E'")";  CUST_E="$(sql "SELECT customer_id FROM brands WHERE code = 'BR-E'")"
BUILDINGS="$(sql "SELECT string_agg(building_id::text, ',' ORDER BY building_id) FROM (SELECT building_id FROM building_prices ORDER BY building_id LIMIT 3) b")"

contact='"job_title":"Marketing Manager","contact_phone":"0811111111","contact_email":"budi@acme.test"'
package() { echo "[{\"mode\":\"package\",\"sales_package_id\":$1,\"tvc_duration_seconds\":15,\"weeks\":$2,\"spots\":90,\"spots_base\":90}]"; }
buildings() { echo "[{\"mode\":\"building\",\"building_ids\":[$BUILDINGS],\"tvc_duration_seconds\":15,\"weeks\":$1,\"spots\":180,\"spots_base\":90}]"; }

echo "==> S1: package placement + package bonus, approved by Head of Sales"
S1="$(call local.salesadmin POST /quotations "{\"sales_owner_user_id\":$SALES1,\"customer_id\":$CUST_A,\"brand_id\":$BRAND_A,\"attention_to\":\"E2E S1 Budi\",$contact,\"discount\":50,\"placement\":$(package "$PKG_LOKAL" 4),\"bonus\":$(package "$PKG_BARU" 2)}" | json_field id)"
call local.salesadmin POST "/quotations/$S1/submit" >/dev/null
call local.hos POST "/quotations/$S1/approve" >/dev/null

echo "==> S2: buildings, returned by Head of Sales"
S2="$(call local.salesadmin POST /quotations "{\"sales_owner_user_id\":$SALES2,\"customer_id\":$CUST_D,\"brand_id\":$BRAND_D,\"attention_to\":\"E2E S2 Sari\",$contact,\"discount\":60,\"placement\":$(buildings 4)}" | json_field id)"
call local.salesadmin POST "/quotations/$S2/submit" >/dev/null
call local.hos POST "/quotations/$S2/return" '{"comment":"E2E: please bring the discount down to 55% and resubmit."}' >/dev/null

echo "==> S3: admin's draft for Sales Two, package placement"
call local.admin POST /quotations "{\"sales_owner_user_id\":$SALES2,\"customer_id\":$CUST_D,\"brand_id\":$BRAND_D,\"attention_to\":\"E2E S3 Dewi\",$contact,\"discount\":40,\"placement\":$(package "$PKG_LOKAL" 6)}" >/dev/null

echo "==> S4: freelance owner at 68%, waiting on Head of BC"
S4="$(call local.salesadmin POST /quotations "{\"sales_owner_user_id\":$FREELANCE,\"customer_id\":$CUST_E,\"brand_id\":$BRAND_E,\"attention_to\":\"E2E S4 Rudi\",$contact,\"discount\":68,\"placement\":$(buildings 2)}" | json_field id)"
call local.salesadmin POST "/quotations/$S4/submit" >/dev/null

echo "==> Done"
sql "SELECT id || '  ' || quote_number || '  ' || status || '  ' || attention_to FROM quotations WHERE attention_to LIKE 'E2E%' ORDER BY id"
