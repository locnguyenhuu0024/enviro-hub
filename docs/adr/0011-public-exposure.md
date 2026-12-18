# ADR 0011 - Public exposure and HTTP edge

Cloudflare Tunnel publishes the web app and API on one HTTPS hostname.
The backend serves the Flutter build from the operator's read-only web
mount. SPA navigation falls back to the app shell, which is revalidated
on each request. MQTT remains available on the trusted LAN.

The API keeps the static bearer credential. Public browser connections
use the tunnel, and cross-origin clients require an explicit allowlist.
The same origin check uses the forwarded scheme only from trusted
proxy networks. The failed-auth limiter shares a bounded in-memory
IP history across REST and WebSocket. Only peers in the configured
trusted proxy networks may supply the Cloudflare client IP.

Use a long random API token and keep trusted proxy CIDRs limited to the
connector addresses seen by the backend. See the
[operations guide](../../infrastructure/README.md#phase-2).

