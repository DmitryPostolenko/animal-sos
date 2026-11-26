#!/bin/sh
set -eu
umask 077

mkdir -p /var/lib/animal-sos/media
chown 65532:65532 /var/lib/animal-sos/media
chmod 0700 /var/lib/animal-sos/media

mkdir -p /var/lib/animal-sos/deletion-journal
chown 65532:65532 /var/lib/animal-sos/deletion-journal
chmod 0700 /var/lib/animal-sos/deletion-journal

for name in otp replay staff case-create push-device media-request media-upload deletion-journal; do
    key_path="/run/auth-keys/$name"
    if [ -s "$key_path" ]; then
        continue
    fi
    pending="$(mktemp /run/auth-keys/key.XXXXXXXX)"
    trap 'rm -f "$pending"' EXIT
    od -An -N32 -tx1 /dev/urandom | tr -d '[:space:]' > "$pending"
    test "$(wc -c < "$pending")" -eq 64
    chown 65532:65532 "$pending"
    if ! ln "$pending" "$key_path"; then
        test -s "$key_path"
    fi
    rm -f "$pending"
    trap - EXIT
done
