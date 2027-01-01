# Examples

Configurations to start from. Each is whole: its first lines say where it goes
and what to change, and nothing else has to be.

## A proxy in front of BillCycle

BillCycle answers plain http, at `127.0.0.1:8080` unless told otherwise, and
leaves https to a proxy in front of it.

| Proxy | The file | It goes in | The certificate |
|---|---|---|---|
| nginx | [`billcycle.conf`](proxy/nginx/billcycle.conf) | `/etc/nginx/conf.d/` | Yours |
| Apache | [`billcycle.conf`](proxy/apache/billcycle.conf) | `/etc/apache2/sites-available/`, or `/etc/httpd/conf.d/` | Yours |
| Caddy | [`Caddyfile`](proxy/caddy/Caddyfile) | `/etc/caddy/` | Caddy gets it, and renews it |
| HAProxy | [`haproxy.cfg`](proxy/haproxy/haproxy.cfg) | `/etc/haproxy/` | Yours |
| Traefik | [`compose.yml`](proxy/traefik/compose.yml) | A folder of its own: it runs Traefik and BillCycle in Docker | Traefik gets it, and renews it |

With no proxy yet, Caddy has the least to set up.

Each of them:

- sends http on to https;
- passes on the host the browser asked for and the visitor's address, and
  believes no address that a visitor claims;
- lets a file to import through, up to 64 MiB, however slowly it comes;
- refuses `/metrics` to everybody, and admin to everybody outside one network;
- compresses BillCycle's pages, scripts and styles;
- leaves the security headers BillCycle sends as they are.

BillCycle takes two settings to go with it:

```bash
PUBLIC_URL=https://billing.example.com
TRUSTED_PROXIES=127.0.0.1
```

With BillCycle in Docker, `TRUSTED_PROXIES` is `172.16.0.0/12`, where Docker's
networks have their addresses. With nginx, Apache, Caddy or HAProxy in Docker
too, on a network the two share, its file names BillCycle's container in place
of `127.0.0.1`, as in `billcycle:8080`.

On Fedora and Red Hat, SELinux keeps nginx and Apache from reaching BillCycle
until it is told to let them: `sudo setsebool -P httpd_can_network_connect on`.

### Whether it works

```bash
curl -I http://billing.example.com/            # 301, or 308 from Caddy, to https
curl https://billing.example.com/health        # "status":"ok"
curl -I https://billing.example.com/metrics    # 403
```

Then sign in to admin, and open your profile. Where you are signed in, it names
the address you came from. If that is `127.0.0.1`, or one that begins `172.`,
BillCycle has not been given `TRUSTED_PROXIES`.

[docs/deploying.md](../../docs/deploying.md#behind-a-proxy) says why each is as it
is, how to let your own monitoring read `/metrics`, and how to give admin an
address of its own.
