# Starts the scanner's egress proxy: CONNECT to the host of S3_ENDPOINT on 443,
# and nothing else.
set -eu
host=${S3_ENDPOINT#https://}
host=${host%%[:/]*}
[ -n "$host" ] && [ "https://$host" = "${S3_ENDPOINT%/}" ] || { echo "S3_ENDPOINT must be https://<host>" >&2; exit 1; }
cat >/tmp/squid.conf <<CONF
http_port 3128
acl bucket dstdomain -n $host
acl tls port 443
http_access allow CONNECT bucket tls
http_access deny all
cache deny all
access_log stdio:/proc/self/fd/1
cache_log /proc/self/fd/2
pid_filename /tmp/squid.pid
coredump_dir /tmp
CONF
exec squid-gnutls -N -f /tmp/squid.conf
