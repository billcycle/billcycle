#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# The directory of a company that bills with BillCycle. The first word says
# which it is:
#
#   openldap   its people are under ou=people,dc=example,dc=net
#   samba      the domain corp.example.net, as Active Directory has it
#
# In both, Farah looks after BillCycle, Kwame bills, Lena reads, and Gustav
# works there and is in no group that gives a role. All of them have the same
# password, and so has the account that looks people up. The certificate of
# either is for 127.0.0.1 and vouches for itself: /company/cert.pem.
set -euo pipefail
umask 077

password='Correct horse 1'

openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj "/CN=The directory" -addext "subjectAltName=IP:127.0.0.1" \
  -keyout /company/key.pem -out /company/cert.pem 2> /dev/null

openldap() {
  mkdir -p /company/config /company/people /run/slapd
  slapadd -F /company/config -n 0 -l /company/openldap.ldif
  slapd -F /company/config -h "ldapi:/// ldap:///"
  # These go in while it runs, which is when it works out who is a member of
  # what.
  ldapadd -Q -Y EXTERNAL -H ldapi:/// -f <(sed "s/PASSWORD/$password/" /company/people.ldif) > /dev/null
  echo "The directory is there."
  exec sleep infinity
}

samba() {
  rm -f /etc/samba/smb.conf
  samba-tool domain provision --server-role=dc --realm=CORP.EXAMPLE.NET --domain=CORP --host-name=dc1 \
    --adminpass="$password" --dns-backend=SAMBA_INTERNAL \
    --option='tls certfile=/company/cert.pem' --option='tls keyfile=/company/key.pem' --option='tls cafile=' 2>&1

  samba-tool user create billcycle "$password"
  samba-tool user create farah "$password" --given-name=Farah --surname=Nasser --mail-address=farah@example.net
  samba-tool user create kwame "$password" --given-name=Kwame --surname=Mensah --mail-address=kwame@example.net
  samba-tool user create lena "$password" --given-name=Lena --surname=Brandt
  samba-tool user create gustav "$password" --given-name=Gustav --surname=Lind
  for group in billcycle-admins billcycle-billing billcycle-viewers accounting; do samba-tool group add "$group"; done
  samba-tool group addmembers billcycle-admins farah
  samba-tool group addmembers billcycle-viewers farah,lena
  # Kwame bills because all of accounting does.
  samba-tool group addmembers accounting kwame
  samba-tool group addmembers billcycle-billing accounting

  # And three who know their password and may still not sign in.
  samba-tool user create left "$password"
  samba-tool user disable left
  samba-tool user create new "$password" --must-change-at-next-login
  samba-tool user create gone "$password"
  samba-tool user setexpiry gone --days=-1
  echo "The directory is there."
  exec /usr/sbin/samba --foreground --no-process-group --debug-stdout
}

"$1"
