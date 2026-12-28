#!/bin/sh
# Starts as root only to give the volumes to the "flav" user, then runs the app as that user.
set -e

if [ "$(id -u)" = 0 ]; then
  attachments=${FLAV_STORAGE_ATTACHMENTS_PATH:-data/attachments}
  mkdir -p "$attachments" logs
  # Older images ran as root and left root-owned files. Only the files that need it are changed.
  find "$attachments" logs ! -user flav -exec chown -h flav:flav {} + ||
    echo "WARNING: cannot give $attachments and logs to the user flav (uid 1000): uploads may fail" >&2
  exec su-exec flav "$@"
fi

exec "$@"
