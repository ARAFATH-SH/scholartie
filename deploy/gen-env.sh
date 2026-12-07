#!/usr/bin/env bash
# Write .env.prod for the production server (docs/deploy.md, "Production on Oracle Cloud").
#
# Run it ON THE SERVER from the repository root, as the user who deploys: deploy/gen-env.sh
# It copies deploy/env.prod.template to .env.prod (mode 600) and fills it in:
# - it asks for the DuckDNS name, your Gmail address and the admin/contact address;
# - it reads the Gmail app password and the Groq API key without showing them;
# - it generates every other secret with openssl (hex, 64 characters, all different);
# - it reads the docker group's id.
# It refuses to replace an existing .env.prod: secrets already in use (the database password,
# the MinIO keys) must not change behind the running stack. To start over on an empty server,
# move the old file away first.
set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$root"
out=.env.prod
template=deploy/env.prod.template

if [[ -e "$out" ]]; then
	echo "gen-env: $out already exists; not replacing it (see the comment at the top of this script)" >&2
	exit 1
fi
command -v openssl >/dev/null || { echo "gen-env: openssl is missing (sudo apt-get install -y openssl)" >&2; exit 1; }

ask() { # ask VAR "prompt" [pattern]
	local value
	while true; do
		read -r -p "$2: " value
		value=${value// /}
		if [[ -n "$value" && ( -z "${3:-}" || "$value" =~ $3 ) && "$value" != *"'"* ]]; then
			printf -v "$1" '%s' "$value"
			return
		fi
		echo "  That does not look right; try again." >&2
	done
}
ask_secret() { # ask_secret VAR "prompt" allow_empty
	local value
	while true; do
		read -r -s -p "$2: " value
		echo
		value=${value// /}
		if [[ "$value" == *"'"* ]]; then echo "  It must not contain a single quote." >&2; continue; fi
		if [[ -n "$value" || "${3:-}" == empty ]]; then
			printf -v "$1" '%s' "$value"
			return
		fi
		echo "  Empty; try again." >&2
	done
}

email_re='^[^@[:space:]]+@[^@[:space:]]+\.[^@[:space:]]+$'
ask site "DuckDNS name only, such as scholartie (the site becomes https://<name>.duckdns.org)" '^[a-z0-9-]+$'
site="$site.duckdns.org"
ask gmail "Gmail address that sends the mail (such as you@gmail.com)" "$email_re"
ask admin_email "Your contact address (Let's Encrypt notices, venue sources' contact)" "$email_re"
ask_secret gmail_app "Gmail app password (16 letters; typing is hidden)"
ask_secret groq "Groq API key (hidden; press Enter to leave the assistant off)" empty

docker_gid=$(getent group docker | cut -d: -f3 || true)
if [[ -z "$docker_gid" ]]; then
	echo "gen-env: no docker group yet; run sudo deploy/server-setup.sh first" >&2
	exit 1
fi

content=$(<"$template")
content=${content//@@SITE_DOMAIN@@/$site}
content=${content//@@ADMIN_EMAIL@@/$admin_email}
content=${content//@@GMAIL_APP_PASSWORD@@/$gmail_app}
content=${content//@@GMAIL@@/$gmail}
content=${content//@@GROQ_API_KEY@@/$groq}
content=${content//@@DOCKER_GID@@/$docker_gid}
# Each @@SECRET@@ gets its own value.
while [[ "$content" == *"@@SECRET@@"* ]]; do
	content=${content/@@SECRET@@/$(openssl rand -hex 32)}
done
if [[ -z "$groq" ]]; then
	content=${content/ASSISTANT_BASE_URL=\'https:\/\/api.groq.com\/openai\/v1\'/ASSISTANT_BASE_URL=\'\'}
fi
if [[ "$content" == *"@@"* ]]; then
	echo "gen-env: a placeholder was left unfilled; nothing written" >&2
	exit 1
fi

umask 077
printf '%s\n' "$content" > "$out"
chmod 600 "$out"
echo "Wrote $out (mode 600) for https://$site."
echo "Next: deploy/deploy.sh deploy"
