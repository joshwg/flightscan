#!/usr/bin/env bash
# ──────────────────────────────────────────────────────────────────────────────
# send-test-email.sh
#
# Sends a test price-drop email via Resend to verify the API key and
# from-address are configured correctly.
#
# Usage:
#   bash scripts/send-test-email.sh recipient@example.com
#   bash scripts/send-test-email.sh               # prompts for address
# ──────────────────────────────────────────────────────────────────────────────
set -euo pipefail

if [ -z "${RESEND_API_KEY:-}" ]; then
  echo "ERROR: RESEND_API_KEY is not set."
  echo "       Export it or add it to ~/.profile first."
  exit 1
fi

FROM="${RESEND_FROM_ADDRESS:-FlightScan <no-reply@flightscan.new-leaf.com>}"

# Recipient from argument or prompt
if [ -n "${1:-}" ]; then
  TO="$1"
else
  printf "Recipient email address: "
  read -r TO
fi

if [ -z "$TO" ]; then
  echo "ERROR: no recipient address given."
  exit 1
fi

echo ""
echo "Sending test email…"
echo "  From : $FROM"
echo "  To   : $TO"
echo ""

PAYLOAD=$(python3 - << PYEOF
import json
subject = "✈️ FlightScan — email test"
html = """<!DOCTYPE html>
<html><head><meta charset="UTF-8"></head>
<body style="margin:0;padding:0;background:#f3f4f6;font-family:Arial,sans-serif;">
<table width="100%" cellpadding="0" cellspacing="0" style="background:#f3f4f6;padding:24px 0;">
  <tr><td align="center">
    <table width="560" cellpadding="0" cellspacing="0"
           style="max-width:560px;width:100%;background:#fff;border-radius:12px;overflow:hidden;box-shadow:0 2px 8px rgba(0,0,0,.08);">
      <tr><td style="background:#1d4ed8;padding:24px 32px;">
        <p style="margin:0;color:#93c5fd;font-size:12px;text-transform:uppercase;letter-spacing:1px;">FlightScan</p>
        <h1 style="margin:6px 0 0;color:#fff;font-size:22px;">✈️ Email test — it works!</h1>
      </td></tr>
      <tr><td style="padding:28px 32px;">
        <p style="margin:0;color:#374151;font-size:15px;">
          This is a test message from <strong>FlightScan</strong>.<br>
          If you received this, email notifications are configured correctly.
        </p>
        <table width="100%" cellpadding="0" cellspacing="0"
               style="margin-top:20px;border-top:1px solid #e5e7eb;padding-top:16px;">
          <tr>
            <td style="padding:5px 0;color:#6b7280;font-size:13px;width:40%;">From</td>
            <td style="padding:5px 0;color:#111827;font-size:13px;font-weight:600;">$FROM</td>
          </tr>
          <tr>
            <td style="padding:5px 0;color:#6b7280;font-size:13px;">To</td>
            <td style="padding:5px 0;color:#111827;font-size:13px;font-weight:600;">$TO</td>
          </tr>
          <tr>
            <td style="padding:5px 0;color:#6b7280;font-size:13px;">Status</td>
            <td style="padding:5px 0;color:#16a34a;font-size:13px;font-weight:700;">✓ Delivered</td>
          </tr>
        </table>
      </td></tr>
      <tr><td style="background:#f9fafb;padding:16px 32px;border-top:1px solid #e5e7eb;">
        <p style="margin:0;color:#9ca3af;font-size:12px;">
          Sent by FlightScan · New Leaf Software, LLC
        </p>
      </td></tr>
    </table>
  </td></tr>
</table>
</body></html>"""

text = """FlightScan — email test

If you received this, email notifications are working correctly.

From:   $FROM
To:     $TO
Status: Delivered

Sent by FlightScan · New Leaf Software, LLC
"""

print(json.dumps({"subject": subject, "html": html, "text": text}))
PYEOF
)

RESPONSE=$(curl -s -X POST "https://api.resend.com/emails" \
  -H "Authorization: Bearer ${RESEND_API_KEY}" \
  -H "Content-Type: application/json" \
  --data-binary @- << JSON
{
  "from": "${FROM}",
  "to": ["${TO}"],
  "subject": $(echo "$PAYLOAD" | python3 -c "import sys,json; print(json.dumps(json.load(sys.stdin)['subject']))"),
  "html":    $(echo "$PAYLOAD" | python3 -c "import sys,json; print(json.dumps(json.load(sys.stdin)['html']))"),
  "text":    $(echo "$PAYLOAD" | python3 -c "import sys,json; print(json.dumps(json.load(sys.stdin)['text']))")
}
JSON
)

echo "$RESPONSE" | python3 - << 'PYEOF'
import sys, json
try:
    d = json.load(sys.stdin)
    if 'id' in d:
        print(f"  SUCCESS — email id: {d['id']}")
        print(f"  Check the inbox at the address you entered.")
    else:
        print(f"  FAILED:")
        print(json.dumps(d, indent=4))
        if 'domain' in str(d).lower() or 'validation' in str(d).lower():
            print()
            print("  HINT: flightscan.new-leaf.com may not be verified in Resend yet.")
            print("  Go to resend.com/domains -> Add Domain -> add the DNS records shown.")
except Exception as e:
    print(f"  Response: {sys.stdin.read()}")
PYEOF
