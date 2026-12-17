# Enviro Hub infrastructure

Run commands from the repository root using Bash on Linux or Git Bash on Windows. Install Go 1.23 or newer for local Go builds and Docker with the Compose v2 plugin. Start Docker Desktop on Windows. The scripts use OpenSSL for random credentials and curl for API checks.

## Set up and run

Copy .env.example to .env at the repository root. Replace each <SET_BY_USER> with a distinct secret. Use URL-safe passwords, such as random hexadecimal strings, because PostgreSQL credentials are interpolated into a connection URL. Use a random token for API access. Restrict read access to the file. MQTT_BIND_ADDR defaults to 127.0.0.1 and LOG_LEVEL defaults to info.

```bash
cp .env.example .env
# Edit .env before proceeding.
docker compose -f infrastructure/docker-compose.yml --env-file .env config -q
docker compose -f infrastructure/docker-compose.yml --env-file .env up -d --build --wait
docker compose -f infrastructure/docker-compose.yml --env-file .env down
```

The API listens at http://127.0.0.1:8080 and protected routes require an Authorization Bearer header. The broker listens on port 1883. The PostgreSQL port stays on the internal Docker network. The down command preserves named volumes.

## Manage nodes

Run provisioning and revocation serially as an operator with access to the Compose project. A node ID uses 3 to 63 lowercase letters, digits or hyphens, begins with a letter or digit, and cannot start with svc-.

```bash
bash infrastructure/scripts/provision-node.sh sim-001
docker compose -f infrastructure/docker-compose.yml --env-file .env --profile sim run --build --rm simulator \
  --broker tcp://mosquitto:1883 --nodes 1 --prefix sim- --interval 2s --cred-dir /creds --duration 30s
bash infrastructure/scripts/revoke-node.sh sim-001
```

Provisioning creates secrets/nodes/<node_id>.env. Deliver that credential through a secure channel. Revocation denies future broker connections and disables backend ingestion for that node.

## LAN access

Set MQTT_BIND_ADDR in .env to the host's trusted LAN address and reapply the Compose stack. Restrict inbound TCP 1883 to the node subnet. For example, on a Linux host using UFW, the host-side rule for an example subnet is:

```bash
sudo ufw allow from 192.168.1.0/24 to any port 1883 proto tcp
```

Docker-published ports can bypass UFW's host input rules. Enforce and verify the source restriction on the Docker forwarding path or with an upstream firewall. MQTT TLS on 8883 is deferred under D-009. Use 1883 on loopback or a trusted isolated LAN because it sends credentials and telemetry without encryption.

## Backup and verify a restore

```bash
bash infrastructure/scripts/backup.sh
bash infrastructure/scripts/test-restore.sh
# Or pass the filename printed by backup.sh.
```

Dumps live in the backups volume. Pause writers while taking and verifying a dump so the current source counts and maximum received_at can be compared to the restored snapshot. Verification creates and drops envirohub_restore_check. Copy required dumps to separate protected storage before deleting volumes.

## Run the integration checks

Run these on a disposable Docker host or after removing the existing envirohub project and its volumes. Run one check at a time. The scripts use port 1883 and 8080 and drop test volumes on exit.

```bash
bash infrastructure/scripts/security-test.sh
bash infrastructure/scripts/e2e.sh
```

Both tests create or reuse secrets/test.env with throwaway credentials and isolate node credentials from the normal secrets/nodes directory. The security test adds a test-only command publisher to exercise inbound command ACLs with a positive control. KEEP_STACK=1 leaves the test project and its credentials for inspection. To clean up a retained test project, use the printed credential directory, set TEST_NODE_DIR to that path relative to infrastructure/, and run Compose with both infrastructure/docker-compose.yml and infrastructure/compose.test.yml, --env-file secrets/test.env, and down -v. Then delete the retained test credential directory.
