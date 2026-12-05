#!/bin/sh
# Makes the secret files the quick start needs, in ./secrets next to this
# script. Run it once, before the first `docker compose up`:
#
#   ./init-secrets.sh
#
# Each secret is a file of its own; the services are given its path, never
# its value. A file that already exists is left exactly as it is, so running
# this again never changes a secret. That matters most for session_secret: it
# signs sign-ins and encrypts what people store in their connections
# (mailbox passwords, their own model keys), and a new one makes all of that
# unreadable.
#
# Your model provider's key is not one of these files: it goes in .env as
# MODEL_PROVIDER_API_KEY. Optional features that take a key file
# (docs/optional-features.md) add theirs to this directory by hand.
set -eu

dir="$(cd "$(dirname "$0")" && pwd)/secrets"

command -v openssl >/dev/null 2>&1 || {
	echo "init-secrets: openssl is needed to make random secrets" >&2
	exit 1
}

# Only you may enter the directory; the files inside are readable by all,
# because the services run as different users inside their containers.
mkdir -p "$dir"
chmod 700 "$dir"

# write NAME VALUE: writes the file unless it is already there.
write() {
	if [ -e "$dir/$1" ]; then
		echo "kept     secrets/$1"
		return
	fi
	printf '%s\n' "$2" > "$dir/$1"
	chmod 0444 "$dir/$1"
	echo "created  secrets/$1"
}

# Hex only: the database password is put into connection URLs as it is.
write postgres_password "$(openssl rand -hex 24)"
write session_secret "$(openssl rand -hex 32)"
# The key Soloclef presents to the LiteLLM proxy, which is also the proxy's
# master key. LiteLLM expects keys to start with sk-.
write litellm_key "sk-$(openssl rand -hex 24)"
# MinIO's root user and password, which are the bucket's credential.
write s3_access_key "soloclef"
write s3_secret_key "$(openssl rand -hex 24)"
# The sandbox service's key; only read when Studio sandboxes are switched on.
write sandbox_api_key "$(openssl rand -hex 32)"
# Valkey's password (../valkey-password.yml). An install made before it
# existed gets it by running this script again; its next `docker compose up -d`
# restarts Valkey with the password and the services that use it.
write valkey_password "$(openssl rand -hex 32)"

echo
echo "Keep a copy of $dir somewhere safe. Without session_secret,"
echo "stored connections cannot be opened again."
