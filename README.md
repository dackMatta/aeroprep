# AeroPrep (Beego)

Part-66 module revision: free module tests, paid revision notes (M-Pesa).

## Run
    go mod tidy            # needs gcc (CGO) for SQLite
    go run .               # http://localhost:8080

Test mode is the default: "payments" succeed instantly so you can try the full flow.

## Go live with M-Pesa (Daraja)
    export MPESA_MODE=live MPESA_KEY=... MPESA_SECRET=... MPESA_SHORTCODE=... \
           MPESA_PASSKEY=... MPESA_CALLBACK_URL=https://yourdomain/mpesa/callback \
           MPESA_BASE=https://api.safaricom.co.ke

## Content
Sample modules, notes and questions are seeded in `models/models.go` (`modules`, `questions`).
Replace them with your own vetted material (delete `aeroprep.db` to re-seed). Price is KES 100 per module.

## Before production
Use HTTPS, a persistent session provider (memory sessions reset on restart), CSRF protection on forms,
rate limiting on login, and restrict the callback to Safaricom IPs.
