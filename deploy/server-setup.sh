#!/usr/bin/env bash
# First-time setup of the production server (docs/deploy.md, "Production on Oracle Cloud" and
# "Azure (temporary)"). Ubuntu LTS on Oracle Cloud's Ampere A1 or on an Azure arm64 VM; also works
# on amd64. It detects which provider's firewall it meets and does not ask. Run it once, as root,
# from the repository root: sudo deploy/server-setup.sh
# Running it again is safe: every step checks first.
#
# What it does:
#  1. Security updates installed automatically (unattended-upgrades, no automatic reboot).
#  2. Docker Engine and the compose plugin from Docker's own apt repository; log rotation and
#     live-restore in /etc/docker/daemon.json; the deploying user joins the docker group.
#  3. Oracle's Ubuntu images block everything but SSH with iptables (INPUT ... REJECT): when
#     that rule exists, opens 80/tcp, 443/tcp and 443/udp before it and saves it, so it survives
#     a reboot. Without that rule (Azure) the step is skipped: open the ports in the Network
#     Security Group instead (docs/deploy.md).
#  4. A swap file (none by default): 8 GB when the machine has under 12 GB of RAM, else 4 GB;
#     swappiness 10.
#  5. The DuckDNS updater (a timer every 5 minutes), with the token you type, kept in
#     /etc/scholartie/duckdns.env (root only).
#  6. The backup (daily) and restore-test (monthly) timers (NFR-14).
set -euo pipefail

if [[ $EUID -ne 0 ]]; then echo "server-setup: run it with sudo" >&2; exit 1; fi
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
user=${SUDO_USER:-ubuntu}
export DEBIAN_FRONTEND=noninteractive

step() { echo; echo "==> $*"; }

step "Packages and automatic security updates"
apt-get update -q
apt-get install -y -q ca-certificates curl git make openssl gnupg unattended-upgrades
cat > /etc/apt/apt.conf.d/20auto-upgrades <<'EOF'
APT::Periodic::Update-Package-Lists "1";
APT::Periodic::Unattended-Upgrade "1";
APT::Periodic::AutocleanInterval "7";
EOF
# Security updates only (Ubuntu's default origins); reboots stay manual (docs/deploy.md).
cat > /etc/apt/apt.conf.d/52scholartie-upgrades <<'EOF'
Unattended-Upgrade::Automatic-Reboot "false";
Unattended-Upgrade::Remove-Unused-Kernel-Packages "true";
EOF

step "Firewall: Oracle's iptables rules (only where they exist)"
# Oracle's Ubuntu image ends INPUT with a REJECT rule; Azure's does not (its firewall is the
# Network Security Group, outside the VM).
if iptables -S INPUT 2>/dev/null | grep -q -- '-j REJECT'; then
	echo "found Oracle's INPUT ... REJECT rule: opening 80 and 443 before it"
	apt-get install -y -q iptables-persistent
	opened=0
	open_port() { # proto port
		if ! iptables -C INPUT -p "$1" --dport "$2" -m state --state NEW -j ACCEPT 2>/dev/null; then
			# Insert above the first REJECT of INPUT.
			local line
			line=$(iptables -L INPUT --line-numbers -n | awk '$2 == "REJECT" {print $1; exit}')
			iptables -I INPUT "${line:-1}" -p "$1" --dport "$2" -m state --state NEW -j ACCEPT
			echo "opened $2/$1"
			opened=1
		else
			echo "$2/$1 already open"
		fi
	}
	open_port tcp 80
	open_port tcp 443
	open_port udp 443
	if [[ $opened == 0 ]]; then
		echo "nothing to save"
	elif ! systemctl is-active --quiet docker; then
		netfilter-persistent save
	else
		# Docker is already running: save only the filter table's INPUT rules we manage, so
		# Docker's own chains are not frozen into rules.v4 (it recreates them on start).
		iptables-save -t filter | grep -v -E 'DOCKER|docker|br-' > /etc/iptables/rules.v4.new
		mv /etc/iptables/rules.v4.new /etc/iptables/rules.v4
	fi
else
	echo "no INPUT ... REJECT rule (not Oracle's image): nothing to open in the server's firewall."
	echo "On Azure, open TCP 80, TCP 443 and UDP 443 in the Network Security Group (docs/deploy.md)."
fi

step "Docker Engine (Docker's apt repository)"
if ! command -v docker >/dev/null; then
	install -m 0755 -d /etc/apt/keyrings
	curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
	chmod a+r /etc/apt/keyrings/docker.asc
	. /etc/os-release
	echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu ${UBUNTU_CODENAME:-$VERSION_CODENAME} stable" \
		> /etc/apt/sources.list.d/docker.list
	apt-get update -q
	apt-get install -y -q docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
fi
mkdir -p /etc/docker
if [[ ! -f /etc/docker/daemon.json ]]; then
	cat > /etc/docker/daemon.json <<'EOF'
{
  "log-driver": "json-file",
  "log-opts": { "max-size": "10m", "max-file": "5" },
  "live-restore": true
}
EOF
	systemctl restart docker
fi
systemctl enable --now docker
usermod -aG docker "$user"

mem_kb=$(awk '/^MemTotal:/ {print $2}' /proc/meminfo)
if (( mem_kb < 12582912 )); then swap_size=8G; else swap_size=4G; fi
step "Swap ($swap_size)"
if ! swapon --show | grep -q /swapfile; then
	if [[ ! -f /swapfile ]]; then
		fallocate -l "$swap_size" /swapfile
		chmod 600 /swapfile
		mkswap /swapfile
	fi
	swapon /swapfile
	grep -q '^/swapfile' /etc/fstab || echo '/swapfile none swap sw 0 0' >> /etc/fstab
fi
echo 'vm.swappiness=10' > /etc/sysctl.d/90-scholartie.conf
sysctl -q --system

step "DuckDNS updater"
install -d -m 0700 /etc/scholartie
if [[ ! -s /etc/scholartie/duckdns.env ]]; then
	read -r -p "DuckDNS name only (such as scholartie): " dd_name
	read -r -s -p "DuckDNS token (from duckdns.org; typing is hidden): " dd_token
	echo
	umask 077
	printf "DUCKDNS_DOMAIN='%s'\nDUCKDNS_TOKEN='%s'\n" "$dd_name" "$dd_token" > /etc/scholartie/duckdns.env
	chmod 600 /etc/scholartie/duckdns.env
fi
install -m 0644 "$root/deploy/systemd/duckdns.service" /etc/systemd/system/duckdns.service
install -m 0644 "$root/deploy/systemd/duckdns.timer" /etc/systemd/system/duckdns.timer

step "Backup and restore-test timers (NFR-14)"
for unit in scholartie-backup.service scholartie-backup.timer scholartie-restore-test.service scholartie-restore-test.timer; do
	sed -e "s|@@ROOT@@|$root|g" -e "s|@@USER@@|$user|g" "$root/deploy/systemd/$unit" > "/etc/systemd/system/$unit"
done
systemctl daemon-reload
systemctl enable --now duckdns.timer scholartie-backup.timer scholartie-restore-test.timer
systemctl start duckdns.service || echo "DuckDNS update failed; check: journalctl -u duckdns"

step "Done"
echo "Kernel: $(uname -r); Landlock: $(cat /sys/kernel/security/lsm 2>/dev/null || echo unknown)"
echo "Log out and back in (so $user is in the docker group), then:"
echo "  cd $root && deploy/gen-env.sh && deploy/deploy.sh deploy"
