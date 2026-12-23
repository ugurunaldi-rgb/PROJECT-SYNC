#!/bin/bash
# Creates the PROJECT SYNC server on Oracle Cloud Always Free, from OCI Cloud Shell:
#   curl -fsSL https://raw.githubusercontent.com/ugurunaldi-rgb/PROJECT-SYNC/main/deploy/oci/provision.sh -o provision.sh
#   NTFY_URL=https://ntfy.sh/TOPIC SSH_PUB='ssh-ed25519 ...' bash provision.sh
# Everything stays inside Always Free: 1 Ampere A1 VM (4 OCPU / 24 GB), 100 GB boot
# volume, 1 VCN, 1 Object Storage bucket for encrypted DB backups, a 1 USD budget alert.
# Safe to re-run: existing resources (found by display name) are reused.
set -euo pipefail
C=${COMPARTMENT:-$OCI_TENANCY}
NAME=projectsync
# MICRO=1: the small always-free AMD server (VM.Standard.E2.1.Micro, 1 OCPU burst / 1 GB) running the
# image GitHub builds (ghcr.io), on a reserved public IP that can later move to the A1 server.
MICRO=${MICRO:-}
if [ -n "$MICRO" ]; then
  VM=$NAME-micro; SHAPE=VM.Standard.E2.1.Micro; SIZES=micro; BOOT_GB=${BOOT_GB:-50}
  IMAGE=${IMAGE:-ghcr.io/ugurunaldi-rgb/project-sync:latest}
else
  VM=$NAME; SHAPE=VM.Standard.A1.Flex; IMAGE=${IMAGE:-}
fi
# A1 sizes to try, largest first ("OCPUS:GB"); Always Free allows 4 OCPU / 24 GB in total.
SIZES=${SIZES:-"4:24 2:12"}; BOOT_GB=${BOOT_GB:-100}
RAW=https://raw.githubusercontent.com/ugurunaldi-rgb/PROJECT-SYNC/main/deploy/oci
q() { oci "$@" --raw-output; }

# Cloud Shell's own key, so this shell can ssh in too.
mkdir -p ~/.ssh; [ -f ~/.ssh/id_rsa ] || ssh-keygen -q -t rsa -b 4096 -N "" -f ~/.ssh/id_rsa  # Cloud Shell runs in FIPS mode: no ed25519
{ cat ~/.ssh/id_rsa.pub; [ -n "${SSH_PUB:-}" ] && echo "$SSH_PUB"; } > ~/projectsync-keys.pub

echo "== network"
VCN=$(q network vcn list -c "$C" --display-name $NAME-vcn --query 'data[0].id')
if [ -z "$VCN" ]; then
  VCN=$(q network vcn create -c "$C" --display-name $NAME-vcn --cidr-blocks '["10.0.0.0/16"]' --dns-label psync --wait-for-state AVAILABLE --query data.id)
fi
IGW=$(q network internet-gateway list -c "$C" --vcn-id "$VCN" --query 'data[0].id')
[ -n "$IGW" ] || IGW=$(q network internet-gateway create -c "$C" --vcn-id "$VCN" --is-enabled true --display-name $NAME-igw --wait-for-state AVAILABLE --query data.id)
RT=$(q network vcn get --vcn-id "$VCN" --query 'data."default-route-table-id"')
oci network route-table update --rt-id "$RT" --force \
  --route-rules "[{\"destination\":\"0.0.0.0/0\",\"destinationType\":\"CIDR_BLOCK\",\"networkEntityId\":\"$IGW\"}]" >/dev/null
SL=$(q network vcn get --vcn-id "$VCN" --query 'data."default-security-list-id"')
# Inbound: only SSH (keys only + fail2ban on the host), HTTP (ACME + redirect), HTTPS/HTTP3, PMTU ICMP.
oci network security-list update --security-list-id "$SL" --force \
  --egress-security-rules '[{"destination":"0.0.0.0/0","protocol":"all","isStateless":false}]' \
  --ingress-security-rules '[
   {"source":"0.0.0.0/0","protocol":"6","tcpOptions":{"destinationPortRange":{"min":22,"max":22}}},
   {"source":"0.0.0.0/0","protocol":"6","tcpOptions":{"destinationPortRange":{"min":80,"max":80}}},
   {"source":"0.0.0.0/0","protocol":"6","tcpOptions":{"destinationPortRange":{"min":443,"max":443}}},
   {"source":"0.0.0.0/0","protocol":"17","udpOptions":{"destinationPortRange":{"min":443,"max":443}}},
   {"source":"0.0.0.0/0","protocol":"1","icmpOptions":{"type":3,"code":4}},
   {"source":"10.0.0.0/16","protocol":"1","icmpOptions":{"type":3}}]' >/dev/null
SUB=$(q network subnet list -c "$C" --vcn-id "$VCN" --query 'data[0].id')
[ -n "$SUB" ] || SUB=$(q network subnet create -c "$C" --vcn-id "$VCN" --cidr-block 10.0.0.0/24 --display-name $NAME-public --dns-label pub --wait-for-state AVAILABLE --query data.id)

echo "== backup bucket"
NS=$(q os ns get --query data)
oci os bucket get -bn $NAME-backups >/dev/null 2>&1 || oci os bucket create -c "$C" --name $NAME-backups --public-access-type NoPublicAccess >/dev/null
# Off-server copies expire after 14 days, as the privacy policy says. The rule
# runs as the Object Storage service, which needs the tenancy policy first.
if [ -z "$(q iam policy list -c "$OCI_TENANCY" --name $NAME-backup-expiry --query 'data[0].id')" ]; then
  oci iam policy create -c "$OCI_TENANCY" --name $NAME-backup-expiry --description "expire old backups" \
    --statements "[\"Allow service objectstorage-$OCI_REGION to manage object-family in tenancy\"]" >/dev/null
  sleep 30 # the policy takes a moment to apply
fi
oci os object-lifecycle-policy put -bn $NAME-backups --force \
  --items '[{"name":"expire-14-days","action":"DELETE","target":"objects","timeAmount":14,"timeUnit":"DAYS","isEnabled":true}]' >/dev/null \
  || echo "WARNING: backup expiry rule not set; run this script again in a few minutes"

echo "== budget alert (1 USD)"
if [ -z "$(q budgets budget list -c "$OCI_TENANCY" --query 'data[0].id')" ]; then
  B=$(q budgets budget create -c "$OCI_TENANCY" --amount 1 --reset-period MONTHLY --target-type COMPARTMENT \
       --targets "[\"$C\"]" --display-name $NAME-free-guard --query data.id)
  [ -n "${BUDGET_EMAIL:-}" ] && oci budgets alert-rule create --budget-id "$B" --type ACTUAL --threshold 1 \
       --threshold-type PERCENTAGE --recipients "$BUDGET_EMAIL" --message "Oracle Cloud harcamasi basladi" >/dev/null
fi

echo "== server"
INST=$(q compute instance list -c "$C" --display-name $VM --query "data[?\"lifecycle-state\"!='TERMINATED'] | [0].id")
if [ -z "$INST" ]; then
  BACKUP_URL=${BACKUP_URL:-}
  if [ -z "$BACKUP_URL" ]; then
    # One write-only pre-authenticated request for the server: it can add backups, not read or delete them.
    for old in $(q os preauth-request list -bn $NAME-backups --query "data[?name=='write-$VM'].id" | tr -d '[]",'); do
      oci os preauth-request delete -bn $NAME-backups --par-id "$old" --force
    done
    P=$(q os preauth-request create -bn $NAME-backups --name write-$VM --access-type AnyObjectWrite \
         --time-expires "$(date -u -d '+10 years' +%Y-%m-%dT%H:%M:%SZ)" --query 'data."access-uri"')
    BACKUP_URL="https://objectstorage.${OCI_REGION}.oraclecloud.com${P}"
  fi
  IMG=$(q compute image list -c "$C" --operating-system "Canonical Ubuntu" --operating-system-version 24.04 \
        --shape $SHAPE --sort-by TIMECREATED --sort-order DESC --limit 1 --query 'data[0].id')
  CI_SRC="$(dirname "$0")/cloud-init.sh"
  { if [ -f "$CI_SRC" ]; then cat "$CI_SRC"; else curl -fsSL $RAW/cloud-init.sh; fi; } | sed "s|__NTFY_URL__|${NTFY_URL:-}|; s|__BACKUP_URL__|$BACKUP_URL|; s|__IMAGE__|$IMAGE|" > ~/projectsync-user-data.sh
  ADS=$(q iam availability-domain list -c "$C" --query 'join(`" "`, data[*].name)')
  for try in $(seq 1 ${TRIES:-60}); do
    for SIZE in $SIZES; do for AD in $ADS; do
      if [ "$SIZE" = micro ]; then SC=(); PUB=false; else SC=(--shape-config "{\"ocpus\":${SIZE%:*},\"memoryInGBs\":${SIZE#*:}}"); PUB=true; fi
      if INST=$(oci compute instance launch -c "$C" --availability-domain "$AD" --display-name $VM \
          --shape $SHAPE "${SC[@]}" \
          --image-id "$IMG" --boot-volume-size-in-gbs $BOOT_GB --subnet-id "$SUB" --assign-public-ip $PUB \
          --hostname-label $VM --ssh-authorized-keys-file ~/projectsync-keys.pub \
          --user-data-file ~/projectsync-user-data.sh --wait-for-state RUNNING \
          --query data.id --raw-output 2>/tmp/launch.err); then break 3; fi
      # Micro shapes exist in one availability domain only: try the next one on any error.
      [ -n "$MICRO" ] && { echo "micro not in $AD: $(grep -oE '"message": "[^"]*' /tmp/launch.err | head -1)"; continue; }
      # Out of capacity and rate limiting (429) are expected while waiting for A1; anything else is a real error.
      grep -qiE 'capacity|TooManyRequests|"status": 429' /tmp/launch.err || { cat /tmp/launch.err; exit 1; }
      echo "no A1 capacity for $SIZE in $AD (try $try): $(grep -oiE 'out of host capacity|TooManyRequests' /tmp/launch.err | head -1)"
      sleep 20
    done; done
    [ "$try" -lt "${TRIES:-60}" ] && sleep 120
  done
  [ -n "$INST" ] || { echo "no capacity yet"; exit 75; }
fi
if [ -n "$MICRO" ]; then
  # Reserved public IP: stays the same when the site moves to another server (same sslip.io name).
  RIP=$(q network public-ip list --scope REGION --lifetime RESERVED -c "$C" --query "data[?\"display-name\"=='$NAME-ip'] | [0].id")
  [ -n "$RIP" ] || RIP=$(q network public-ip create -c "$C" --lifetime RESERVED --display-name $NAME-ip --query data.id)
  VNIC=$(q compute instance list-vnics --instance-id "$INST" --query 'data[0].id')
  PRIV=$(q network private-ip list --vnic-id "$VNIC" --query 'data[0].id')
  oci network public-ip update --public-ip-id "$RIP" --private-ip-id "$PRIV" --wait-for-state ASSIGNED >/dev/null
fi
IP=$(q compute instance list-vnics --instance-id "$INST" --query 'data[0]."public-ip"')
echo "== ready: ssh ubuntu@$IP   site: https://$(echo "$IP" | tr . -).sslip.io (first boot builds for ~10 min)"
