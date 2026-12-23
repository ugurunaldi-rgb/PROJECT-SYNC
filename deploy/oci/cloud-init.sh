#!/bin/bash
# PROJECT SYNC - OCI Ampere A1 Ubuntu first-boot setup (runs once as root).
# deploy/oci/provision.sh fills __NTFY_URL__ and __BACKUP_URL__ and passes this as user data.
set -euxo pipefail
exec > /var/log/projectsync-init.log 2>&1
export DEBIAN_FRONTEND=noninteractive

# Host firewall: OCI Ubuntu images only allow 22; open 80/443 (tcp) and 443/udp.
iptables -I INPUT 6 -m state --state NEW -p tcp --dport 80 -j ACCEPT
iptables -I INPUT 6 -m state --state NEW -p tcp --dport 443 -j ACCEPT
iptables -I INPUT 6 -m state --state NEW -p udp --dport 443 -j ACCEPT
netfilter-persistent save || true

# 4 GB swap (builds on ARM).
fallocate -l 4G /swapfile && chmod 600 /swapfile && mkswap /swapfile && swapon /swapfile
echo '/swapfile none swap sw 0 0' >> /etc/fstab

apt-get update
apt-get install -y ca-certificates curl git openssl fail2ban unattended-upgrades
# Security updates install themselves; reboot at 04:30 only when a kernel update needs it.
cat > /etc/apt/apt.conf.d/52projectsync <<'UU'
Unattended-Upgrade::Automatic-Reboot "true";
Unattended-Upgrade::Automatic-Reboot-Time "04:30";
UU
# SSH: keys only, no root; fail2ban bans brute force.
sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication no/; s/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config
systemctl restart ssh || systemctl restart sshd || true
systemctl enable --now fail2ban
curl -fsSL https://get.docker.com | sh
usermod -aG docker ubuntu

git clone https://github.com/ugurunaldi-rgb/PROJECT-SYNC /opt/project-sync
cd /opt/project-sync
# The public IP may be attached a moment after boot (reserved IP): wait for internet.
for i in $(seq 1 60); do IP=$(curl -fsS -m 10 https://api.ipify.org) && break; sleep 10; done
DOMAIN="$(echo "$IP" | tr . -).sslip.io"
umask 077
cat > .env <<ENV
POSTGRES_PASSWORD=$(openssl rand -hex 24)
CLOUDSYNC_SECRET_KEY=$(openssl rand -base64 48 | tr -d '\n')
CLOUDSYNC_DOMAIN=$DOMAIN
CLOUDSYNC_PUBLIC_URL=https://$DOMAIN
CLOUDSYNC_TRUST_PROXY=1
ENV
NTFY_URL='__NTFY_URL__'
if [ -n "$NTFY_URL" ]; then
  echo "CLOUDSYNC_WEBHOOK_URL=ntfy+$NTFY_URL" >> .env
  echo "$NTFY_URL" > /etc/projectsync-ntfy
fi
BACKUP_URL='__BACKUP_URL__'
[ -n "$BACKUP_URL" ] && echo "$BACKUP_URL" > /etc/projectsync-backup-url && chmod 600 /etc/projectsync-backup-url
# No ACME contact e-mail: drop Caddy's global email option (kept out of git pulls).
sed -i '/^{$/,/^}$/d' deploy/Caddyfile && git update-index --skip-worktree deploy/Caddyfile
chown -R ubuntu:ubuntu /opt/project-sync
openssl rand -base64 48 > .backup-key && chmod 600 .backup-key
IMAGE='__IMAGE__'
if [ -n "$IMAGE" ]; then
  # Small servers (1 GB RAM) run the image built by GitHub instead of building here.
  echo "CLOUDSYNC_IMAGE=$IMAGE" >> .env
  docker compose --profile public pull
  docker compose --profile public up -d --no-build
else
  docker compose --profile public up -d --build
fi

# Daily Postgres backup at 03:30, at most 14 days (manual db-*.sql.gz dumps too); optional upload to OCI Object
# Storage when /etc/projectsync-backup-url holds a bucket pre-authenticated URL.
mkdir -p /opt/backups
cat > /usr/local/bin/projectsync-backup <<'BK'
#!/bin/bash
set -euo pipefail
cd /opt/project-sync
f=/opt/backups/db-$(date -u +%Y%m%d-%H%M).sql.gz
docker compose exec -T db pg_dump -U cloudsync cloudsync | gzip \
  | openssl enc -aes-256-cbc -pbkdf2 -salt -pass file:/opt/project-sync/.backup-key > "$f.enc"
f="$f.enc"
find /opt/backups -name 'db-*.sql.gz*' -mtime +13 -delete
if [ -s /etc/projectsync-backup-url ]; then
  curl -fsS -X PUT --data-binary @"$f" "$(cat /etc/projectsync-backup-url)$(basename "$f")" >/dev/null
fi
BK
chmod 700 /usr/local/bin/projectsync-backup
echo '30 3 * * * root /usr/local/bin/projectsync-backup >> /var/log/projectsync-backup.log 2>&1' > /etc/cron.d/projectsync-backup
# Health check every 5 min: ntfy push when the site stops answering
# (topic in /etc/projectsync-ntfy, e.g. https://ntfy.sh/TOPIC).
cat > /usr/local/bin/projectsync-health <<HC
#!/bin/bash
url=https://$DOMAIN/healthz; flag=/run/projectsync-down
if curl -fsS -m 20 "\$url" >/dev/null; then
  [ -f \$flag ] && rm -f \$flag && [ -s /etc/projectsync-ntfy ] && curl -fsS -d "PROJECT SYNC tekrar ayakta" "\$(cat /etc/projectsync-ntfy)" >/dev/null
else
  [ -f \$flag ] || { touch \$flag; [ -s /etc/projectsync-ntfy ] && curl -fsS -H "Priority: high" -d "PROJECT SYNC yanit vermiyor: \$url" "\$(cat /etc/projectsync-ntfy)" >/dev/null; }
fi
HC
chmod 755 /usr/local/bin/projectsync-health
echo '*/5 * * * * root /usr/local/bin/projectsync-health' > /etc/cron.d/projectsync-health
echo "DONE https://$DOMAIN"
