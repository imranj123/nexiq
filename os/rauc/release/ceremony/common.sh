# shellcheck shell=bash
# Shared by the ceremony scripts (docs/runbooks/key-ceremony.md).
# shellcheck disable=SC2034  # NAME_PREFIX and START are read by the scripts that source this
set -euo pipefail
command -v openssl >/dev/null || { echo "openssl not found" >&2; exit 1; }

# A rehearsal (tests, practice) names everything REHEARSAL so its output can
# never pass for the production root, and may run on a networked machine.
REHEARSAL="${NEXIQ_CEREMONY_REHEARSAL:-0}"
NAME_PREFIX="NEXIQ"
[ "$REHEARSAL" = 1 ] && NAME_PREFIX="REHEARSAL NEXIQ (never use)"

# Dates: certificates and CRLs start on 2020-01-01, because a Pi has no RTC
# and checks them against a clock that may sit at the image's build time.
START=20200101000000Z

# The root's key never touches a networked machine: refuse while any
# interface other than loopback is up.
require_offline() {
	[ "$REHEARSAL" = 1 ] && return 0
	if [ ! -d /sys/class/net ]; then
		echo "ceremony: run this on the air-gapped Linux machine (no /sys/class/net here)" >&2
		exit 1
	fi
	for dev in /sys/class/net/*; do
		name="$(basename "$dev")"
		[ "$name" = lo ] && continue
		# Interfaces are directories; bonding_masters, a control file the
		# bonding driver adds here, is not one and has no operstate.
		[ -d "$dev" ] || continue
		if [ "$(cat "$dev/operstate" 2>/dev/null)" != down ]; then
			echo "ceremony: network interface $name is not down; disconnect it and try again" >&2
			exit 1
		fi
	done
}

# YYYYMMDDHHMMSSZ, this many days from now (GNU and BSD date).
days_ahead() {
	date -u -d "+$1 days" +%Y%m%d%H%M%SZ 2>/dev/null || date -u -v+"$1"d +%Y%m%d%H%M%SZ
}

fingerprint() { openssl x509 -in "$1" -noout -fingerprint -sha256 | cut -d= -f2; }

# An openssl ca configuration over the root's state directory.
ca_config() { # dir
	cat <<CNF
[ca]
default_ca = root
[root]
dir = $1
database = \$dir/index.txt
serial = \$dir/serial
crlnumber = \$dir/crlnumber
new_certs_dir = \$dir/issued
certificate = \$dir/root-ca.cert.pem
private_key = \$dir/root-ca.key.pem
default_md = sha256
policy = anything
unique_subject = no
copy_extensions = none
[anything]
commonName = supplied
organizationName = optional
[rootca]
basicConstraints = critical, CA:true
keyUsage = critical, keyCertSign, cRLSign
subjectKeyIdentifier = hash
[signer]
basicConstraints = critical, CA:false
keyUsage = critical, digitalSignature
extendedKeyUsage = critical, codeSigning
subjectKeyIdentifier = hash
authorityKeyIdentifier = keyid
[crl]
authorityKeyIdentifier = keyid
CNF
}

pem_only() { sed -n '/-----BEGIN CERTIFICATE-----/,/-----END CERTIFICATE-----/p' "$1" >"$1.pem" && mv "$1.pem" "$1"; }

log() { printf '%s  %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*" | tee -a "$TRANSCRIPT"; }
