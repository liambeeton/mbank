#!/usr/bin/env bash
# Generates a local ECC certificate chain for mBank development mTLS.

# Fail fast and keep generated private keys readable only by the current user.
set -euo pipefail
umask 077

this_script_directory="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "${this_script_directory}"

mkdir -p certs
cd certs

show_certificate() {
	openssl x509 -in "$1" -noout -text
}

# Create the local development CA key and certificate profile.
openssl ecparam -name prime256v1 -genkey -noout -out ca.key

cat > ca.conf <<'EOF'
[ req ]
default_md         = sha256
prompt             = no
distinguished_name = req_distinguished_name
x509_extensions    = v3_ca

[ req_distinguished_name ]
C                  = US
ST                 = New York
L                  = New York City
O                  = mBank
CN                 = mBank Development Root CA

[ v3_ca ]
subjectKeyIdentifier   = hash
authorityKeyIdentifier = keyid:always,issuer
basicConstraints       = critical, CA:true
keyUsage               = critical, keyCertSign, cRLSign
EOF

# Issue a self-signed CA certificate that will sign both mTLS leaf certificates.
openssl req -x509 -new -key ca.key -sha256 -days 365 -out ca.crt -config ca.conf -extensions v3_ca
show_certificate ca.crt

# Create the server identity used by the gRPC service.
openssl ecparam -name prime256v1 -genkey -noout -out server.key

# The server certificate must validate for localhost, Docker Compose, and the
# project-specific local hostname.
cat > server.conf <<'EOF'
[ req ]
default_md         = sha256
prompt             = no
distinguished_name = req_distinguished_name

[ req_distinguished_name ]
C                  = US
ST                 = New York
L                  = New York City
O                  = mBank
OU                 = Platform
CN                 = mbank.local

[ cert_ext ]
basicConstraints       = critical, CA:false
keyUsage               = critical, digitalSignature
extendedKeyUsage       = serverAuth
subjectKeyIdentifier   = hash
authorityKeyIdentifier = keyid,issuer
subjectAltName         = @alt_names

[ alt_names ]
DNS.1              = localhost
DNS.2              = server
DNS.3              = mbank.local
IP.1               = 127.0.0.1
EOF

# Generate and sign the server certificate with the local CA.
openssl req -new -key server.key -out server.csr -config server.conf

openssl x509 -req -in server.csr -CA ca.crt -CAkey ca.key -CAcreateserial -out server.crt -days 90 -sha256 -extfile server.conf -extensions cert_ext
show_certificate server.crt

# Create the client identity used by the demo client for mTLS authentication.
openssl ecparam -name prime256v1 -genkey -noout -out client.key

# The client certificate is intentionally scoped for clientAuth only.
cat > client.conf <<'EOF'
[ req ]
default_md         = sha256
prompt             = no
distinguished_name = req_distinguished_name

[ req_distinguished_name ]
C                  = US
ST                 = New York
L                  = New York City
O                  = mBank
OU                 = Platform
CN                 = mbank-client.local

[ cert_ext ]
basicConstraints       = critical, CA:false
keyUsage               = critical, digitalSignature
extendedKeyUsage       = clientAuth
subjectKeyIdentifier   = hash
authorityKeyIdentifier = keyid,issuer
EOF

# Generate and sign the client certificate with the same local CA.
openssl req -new -key client.key -out client.csr -config client.conf

openssl x509 -req -in client.csr -CA ca.crt -CAkey ca.key -CAcreateserial -out client.crt -days 90 -sha256 -extfile client.conf -extensions cert_ext
show_certificate client.crt

# Verify the issued certificates against the intended TLS purposes.
openssl verify -CAfile ca.crt -purpose sslserver server.crt

openssl verify -CAfile ca.crt -purpose sslclient client.crt
