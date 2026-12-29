// Copyright 2026 The BillCycle Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

//go:build conformance

package conformance

import (
	"bufio"
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"net/http"
	"net/textproto"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The names that the examples have for BillCycle's address, and for admin's
// once it has one of its own.
const (
	billing = "billing.example.com"
	admin   = "admin.example.com"
)

// The two networks that visitors are on, both of addresses that are kept for
// examples. The first takes the place of the one that each file has for staff.
const (
	staffNetwork   = "198.51.100.0/24"
	outsideNetwork = "203.0.113.0/24"
)

// examples are the files, where a release has them under examples.
var examples = map[string]string{
	"nginx":   "nginx/billcycle.conf",
	"apache":  "apache/billcycle.conf",
	"caddy":   "caddy/Caddyfile",
	"haproxy": "haproxy/haproxy.cfg",
	"traefik": "traefik/compose.yml",
}

// TestProxies puts each proxy that there is an example for in front of a
// BillCycle, with the file as it is but for the network that staff are on, and
// then again with admin at an address of its own, which the end of each file
// says how to have. Staff and everybody else come through it, each from a
// network of their own.
func TestProxies(t *testing.T) {
	if _, err := os.Stat("../build/spa/index.html"); err != nil {
		t.Fatal("the interface is not built, and a proxy has its scripts to compress: make ui")
	}
	n := network(t)
	for i, name := range slices.Sorted(maps.Keys(examples)) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := n.site(t, name, 10+i, false)
			as := s.signsIn(t, "https://"+billing)
			arrives := s.sendsSlowly(t, as)
			s.goesOnToHTTPS(t)
			s.leavesHeaders(t)
			s.keepsMetrics(t)
			s.keepsAdmin(t)
			s.saysWhoAsks(t)
			s.compresses(t)
			s.takesImports(t, as)
			arrives()
			s.outlivesRestart(t, name == "caddy")
		})
		t.Run(name+"_apart", func(t *testing.T) {
			t.Parallel()
			n.site(t, name, 30+i, true).keepsAdminApart(t)
		})
	}
}

// networks are where visitors come from, and who comes.
type networks struct {
	staff, outside string // the networks, by their names in Docker
	files          string // the certificates, and the files to import
	colleague      visitor
	stranger       visitor
}

func network(t *testing.T) *networks {
	t.Helper()
	docker(t, "build", "--quiet", "--tag", "billcycle-conformance-visitor", "--target", "visitor", "proxies")
	n := &networks{staff: named(t, "staff"), outside: named(t, "outside"), files: t.TempDir()}
	certificates(t, n.files)
	// An import file is at most 64 MiB, and BillCycle takes it for an archive
	// by its first two letters.
	for file, size := range map[string]int{"slow.zip": 7 << 20, "largest.zip": 64 << 20, "larger.zip": 70 << 20} {
		content := make([]byte, size)
		_, _ = rand.Read(content)
		write(t, filepath.Join(n.files, file), append([]byte("PK"), content[2:]...))
	}
	for name, addresses := range map[string]string{n.staff: staffNetwork, n.outside: outsideNetwork} {
		_ = command("docker", "network", "rm", name).Run()
		docker(t, "network", "create", "--internal", "--subnet", addresses, name)
		t.Cleanup(func() { _ = command("docker", "network", "rm", name).Run() })
	}
	comes := func(who, from, address string) visitor {
		return visitor{address: address, in: container(t, who, "--network", from, "--ip", address,
			"--volume", n.files+":/files:ro", "--entrypoint", "sleep", "billcycle-conformance-visitor", "infinity")}
	}
	n.colleague = comes("colleague", n.staff, "198.51.100.200")
	n.stranger = comes("stranger", n.outside, "203.0.113.200")
	return n
}

// site is a BillCycle behind a proxy.
type site struct {
	*networks
	app, host string // the containers of BillCycle, and of whoever is beside it
	at        int    // the last number of its address, on both networks
	anyone    bool   // its certificate is from no authority that visitors know
	cookies   string
}

func (n *networks) site(t *testing.T, name string, at int, apart bool) *site {
	t.Helper()
	billcycle, err := program()
	if err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(filepath.Join("../.deploy/examples/proxy", examples[name]))
	if err != nil {
		t.Fatal(err)
	}
	example := strings.ReplaceAll(string(text), "10.0.0.0/24", staffNetwork)
	if apart {
		example = withAdminApart(t, name, example)
	}
	file := filepath.Join(t.TempDir(), filepath.Base(examples[name]))
	write(t, file, []byte(example))

	s := &site{networks: n, at: at, cookies: "/tmp/" + named(t, "cookies")}
	if name == "traefik" {
		s.composed(t, file, billcycle)
	} else {
		s.beside(t, name, file, billcycle, apart)
	}
	until(t, name+" in front of BillCycle", func() error {
		if got := s.tries(t, n.stranger, "GET", "https://"+billing+"/health"); got.status != http.StatusOK {
			return fmt.Errorf("it answers %d: %s", got.status, got.trouble)
		}
		return nil
	})
	return s
}

// beside runs the proxy on the computer that BillCycle runs on, as all of the
// examples but Traefik's are for: what they listen to, both have at 127.0.0.1.
func (s *site) beside(t *testing.T, name, file, billcycle string, apart bool) {
	t.Helper()
	image := "billcycle-conformance-" + name
	docker(t, "build", "--quiet", "--tag", image, "--target", name, "proxies")
	s.host = container(t, "host", "--network", s.staff, "--ip", "198.51.100."+strconv.Itoa(s.at),
		"--entrypoint", "sleep", "billcycle-conformance-visitor", "infinity")
	docker(t, "network", "connect", "--ip", "203.0.113."+strconv.Itoa(s.at), s.outside, s.host)
	here := []string{"--network", "container:" + s.host}

	settings := []string{"--env", "ADDR=127.0.0.1:8080", "--env", "TRUSTED_PROXIES=127.0.0.1"}
	if apart {
		settings = append(settings, "--env", "ADMIN_ADDR=127.0.0.1:8081", "--env", "ADMIN_PUBLIC_URL=https://"+admin)
	}
	s.app = container(t, "app", slices.Concat(here, settings, []string{
		"--env", "APP_ENV=production", "--env", "PUBLIC_URL=https://" + billing, "--env", "LOG_FORMAT=json",
		"--env", "SECRET_KEY=" + secret(), "--env", "DB_NAME=/data/billcycle.db", "--tmpfs", "/data:mode=1777", "--workdir", "/data",
		"--volume", billcycle + ":/billcycle:ro", "--entrypoint", "/billcycle", "billcycle-conformance-visitor",
	})...)

	certificate := []string{"--volume", s.files + "/" + billing + ":/etc/ssl/" + billing + ":ro", "--volume", s.files + "/" + admin + ":/etc/ssl/" + admin + ":ro"}
	var runs []string
	switch name {
	case "nginx":
		runs = append(certificate, "--volume", file+":/etc/nginx/conf.d/billcycle.conf:ro", image)
	case "apache":
		runs = append(certificate, "--volume", file+":/etc/apache2/sites-available/billcycle.conf:ro",
			image, "sh", "-ec", turnedOn(t, file)+"exec apachectl -D FOREGROUND")
	case "haproxy":
		runs = []string{"--user", "root", "--volume", file + ":/etc/haproxy/haproxy.cfg:ro", "--volume", s.files + "/haproxy:/etc/haproxy/certs:ro",
			image, "haproxy", "-f", "/etc/haproxy/haproxy.cfg"}
	case "caddy": // No authority would sign for the name of an example.
		runs, s.anyone = []string{"--volume", file + ":/etc/caddy/example:ro", "--volume", s.files + "/Caddyfile:/etc/caddy/Caddyfile:ro", image}, true
	}
	container(t, "proxy", append(here, runs...)...)
}

// turnedOn is what Apache's file says turns it on.
func turnedOn(t *testing.T, file string) string {
	t.Helper()
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	commands := regexp.MustCompile(`(?m)^#   (a2en(?:mod|site) .*)$`).FindAllStringSubmatch(string(text), -1)
	if len(commands) != 2 {
		t.Fatalf("the file has %d commands that turn it on, where there were two", len(commands))
	}
	return commands[0][1] + "\n" + commands[1][1] + "\n"
}

// composed starts Traefik's example, which has BillCycle in it. What differs is
// where BillCycle comes from, that nothing is open on this computer, and that
// Traefik minds the one BillCycle alone that is started with it.
func (s *site) composed(t *testing.T, file, billcycle string) {
	t.Helper()
	project := named(t, "")
	compose := func(more ...string) *exec.Cmd {
		with := command("docker", append([]string{"compose", "--project-name", project, "--file", file}, more...)...)
		with.Env = append(os.Environ(), "SECRET_KEY="+secret())
		return with
	}
	var example struct {
		Services struct {
			Traefik struct {
				Command []string `json:"command"`
			} `json:"traefik"`
		} `json:"services"`
	}
	said, err := compose("config", "--format", "json").Output()
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(said, &example); err != nil {
		t.Fatal(err)
	}
	command, _ := json.Marshal(append(example.Services.Traefik.Command,
		"--providers.docker.constraints=Label(`com.docker.compose.project`,`"+project+"`)"))
	override := filepath.Join(filepath.Dir(file), "override.yml")
	write(t, override, fmt.Appendf(nil, `services:
  traefik:
    command: %s
    ports: !reset []
    networks:
      default: {}
      staff: {ipv4_address: 198.51.100.%[2]d}
      outside: {ipv4_address: 203.0.113.%[2]d}
  app:
    image: billcycle-conformance-visitor
    entrypoint: /billcycle
    environment: {APP_ENV: production, ADDR: "0.0.0.0:8080", LOG_FORMAT: json, DB_NAME: /tmp/billcycle.db}
    working_dir: /tmp
    volumes: ["%[3]s:/billcycle:ro"]
networks:
  default: {internal: true}
  staff: {external: true, name: %[4]s}
  outside: {external: true, name: %[5]s}
`, command, s.at, billcycle, s.staff, s.outside))

	_ = compose("down", "--volumes").Run()
	t.Cleanup(func() {
		if t.Failed() {
			said, _ := compose("logs", "--tail", "20").CombinedOutput()
			t.Logf("the last of what they said:\n%s", said)
		}
		_ = compose("down", "--volumes").Run()
	})
	if said, err := compose("--file", override, "up", "--detach").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, said)
	}
	s.app, s.anyone = project+"-app-1", true
	s.host = container(t, "host", "--network", "container:"+s.app, "--entrypoint", "sleep", "billcycle-conformance-visitor", "infinity")
}

// withAdminApart is an example with admin at an address of its own, by doing
// what the last comment in each of them says.
func withAdminApart(t *testing.T, name, text string) string {
	t.Helper()
	cut := func(from, to string) {
		start := strings.Index(text, from)
		if start < 0 {
			t.Fatalf("%q is not in it any more", from)
		}
		length := strings.Index(text[start:], to)
		if length < 0 {
			t.Fatalf("nor is %q after %q", to, from)
		}
		text = text[:start] + text[start+length+len(to):]
	}
	uncomment := func(from string) {
		start := strings.Index(text, from)
		if start < 0 {
			t.Fatalf("%q is not in it any more", from)
		}
		text = text[:start] + regexp.MustCompile(`(?m)^#`).ReplaceAllString(text[start:], "")
	}
	switch name {
	case "nginx":
		cut("    location /admin {", "    }\n")
		cut("    location /api/v1/admin {", "    }\n")
		uncomment("#server {")
	case "apache":
		cut(`    <LocationMatch "^/(admin`, "</LocationMatch>\n")
		uncomment("#<VirtualHost *:80>")
	case "caddy":
		cut("\t@outsiders {", "respond @outsiders 403\n")
		uncomment("#admin.example.com {")
	case "haproxy":
		cut("    http-request deny if { path,url_dec -m beg /admin", "\n")
		uncomment("#backend billcycle_admin")
		use := "    use_backend billcycle if { req.hdr(host),host_only -i billing.example.com }\n"
		text = strings.Replace(text, use, use+"    use_backend billcycle_admin if { req.hdr(host),host_only -i admin.example.com }\n", 1)
		certificate := " crt /etc/haproxy/certs/billing.example.com.pem"
		text = strings.ReplaceAll(text, certificate, certificate+" crt /etc/haproxy/certs/admin.example.com.pem")
	case "traefik":
		cut("      # Admin, from your own network alone.", "ipallowlist.sourcerange: "+staffNetwork+"\n")
		text = regexp.MustCompile(`(?m)^      #(ADMIN_|traefik\.)`).ReplaceAllString(text, "      $1")
	}
	return text
}

// visitor is somebody with a browser, which here is curl.
type visitor struct{ in, address string }

// answer is what a visitor gets.
type answer struct {
	status  int
	header  http.Header
	body    string
	trouble string // what curl says when there is none
}

func (a answer) isJSON() bool {
	return strings.HasPrefix(a.header.Get("Content-Type"), "application/json")
}

// tries asks for something through the proxy.
func (s *site) tries(t *testing.T, who visitor, method, url string, more ...string) answer {
	t.Helper()
	at := "198.51.100."
	if who == s.stranger {
		at = "203.0.113."
	}
	at += strconv.Itoa(s.at)
	known := []string{"--cacert", "/files/authority.pem"}
	if s.anyone {
		known = []string{"--insecure"}
	}
	to := []string{"exec", who.in, "curl", "--silent", "--show-error", "--include", "--path-as-is", "--max-time", "170", "--request", method}
	for _, name := range []string{billing, admin} {
		to = append(to, "--resolve", name+":443:"+at, "--resolve", name+":80:"+at)
	}
	return asked(slices.Concat(to, known, more, []string{url})...)
}

// gets is tries for what is only looked at.
func (s *site) gets(t *testing.T, who visitor, url string, more ...string) answer {
	t.Helper()
	return s.tries(t, who, "GET", url, more...)
}

// itself asks BillCycle, with no proxy between.
func (s *site) itself(host, path string, port int) answer {
	return asked("exec", s.host, "curl", "--silent", "--show-error", "--include", "--path-as-is", "--header", "Host: "+host,
		fmt.Sprintf("http://127.0.0.1:%d%s", port, path))
}

// asked reads what curl says: the last of the headers, as one that says to go
// on comes before those of the answer to a large file, and what follows them.
func asked(args ...string) answer {
	var said, trouble bytes.Buffer
	curl := command("docker", args...)
	curl.Stdout, curl.Stderr = &said, &trouble
	_ = curl.Run()
	a := answer{header: http.Header{}, trouble: strings.TrimSpace(trouble.String())}
	in := bufio.NewReader(&said)
	for {
		first, err := in.ReadString('\n')
		if err != nil {
			return a
		}
		_, rest, _ := strings.Cut(first, " ")
		a.status, _ = strconv.Atoi(strings.TrimSpace(strings.SplitN(rest, " ", 2)[0]))
		header, err := textproto.NewReader(in).ReadMIMEHeader()
		if err != nil {
			return a
		}
		if a.header = http.Header(header); a.status >= 200 {
			break
		}
	}
	body := new(strings.Builder)
	_, _ = in.WriteTo(body)
	a.body = body.String()
	return a
}

func (s *site) goesOnToHTTPS(t *testing.T) {
	t.Helper()
	got := s.gets(t, s.stranger, "http://"+billing+"/i/abc?x=1&y=%2F")
	if to := got.header.Get("Location"); (got.status != 301 && got.status != 308) || to != "https://"+billing+"/i/abc?x=1&y=%2F" {
		t.Errorf("http answers %d, and leads to %q", got.status, to)
	}
}

// ofTheWay are the headers that are a proxy's own business.
var ofTheWay = []string{"Date", "Content-Length", "Transfer-Encoding", "Connection", "Keep-Alive", "Server", "Via", "Alt-Svc", "Vary",
	"X-Request-Id", "Accept-Ranges"}

// leavesHeaders: those that BillCycle sends, such as what a page may load, get
// to the browser as they are, with none twice and none added.
func (s *site) leavesHeaders(t *testing.T) {
	t.Helper()
	for path, who := range map[string]visitor{"/": s.stranger, "/admin/": s.colleague, "/api/v1/portal/session": s.stranger} {
		sent, got := s.itself(billing, path, 8080), s.gets(t, who, "https://"+billing+path)
		for _, name := range ofTheWay {
			sent.header.Del(name)
			got.header.Del(name)
		}
		if sent.status != got.status || !maps.EqualFunc(sent.header, got.header, slices.Equal) {
			t.Errorf("%s is %d with %v, and through the proxy %d with %v", path, sent.status, sent.header, got.status, got.header)
		}
	}
}

// keepsMetrics: nobody reads them through the proxy, however they write it.
func (s *site) keepsMetrics(t *testing.T) {
	t.Helper()
	const has = "billcycle_build_info"
	if !strings.Contains(s.itself(billing, "/metrics", 8080).body, has) {
		t.Errorf("BillCycle has no %s itself", has)
	}
	for _, path := range []string{"/metrics", "/%6Detrics", "/%6d%65trics", "/metrics?x=1", "/metrics/", "//metrics", "/./metrics",
		"/x/../metrics", "/x/%2e%2e/metrics", "/METRICS"} {
		for _, who := range []visitor{s.stranger, s.colleague} {
			got := s.gets(t, who, "https://"+billing+path)
			if got.status == 0 || strings.Contains(got.body, has) {
				t.Errorf("%s gives %s the metrics, or nothing: %d %s", path, who.address, got.status, got.trouble)
			}
			if (path == "/metrics" || path == "/%6Detrics") && got.status != http.StatusForbidden {
				t.Errorf("%s answers %d", path, got.status)
			}
		}
	}
}

// keepsAdmin: staff get to it from their network, and nobody from elsewhere.
func (s *site) keepsAdmin(t *testing.T) {
	t.Helper()
	page := s.itself(billing, "/admin/", 8080).body
	if page == "" || page == s.itself(billing, "/", 8080).body {
		t.Fatal("admin's page is the customers', or none")
	}
	for _, path := range []string{"/admin", "/admin/", "/%61dmin/", "/admin/settings/payments", "/%61%64min/sign-in", "//admin/", "/./admin/",
		"/x/../admin/", "/x/%2e%2e/admin/", "/ADMIN/"} {
		if got := s.gets(t, s.stranger, "https://"+billing+path); got.status == 0 || got.body == page || strings.Contains(got.body, "admin-base") {
			t.Errorf("%s gives a stranger admin, or nothing: %d %s", path, got.status, got.trouble)
		}
	}
	for _, path := range []string{"/api/v1/admin/session", "/api/v1/%61dmin/session", "/api/v1//admin/session", "/api/v1/x/../admin/session",
		"/%61pi/v1/admin/setup", "/api/v1/admin/setup"} {
		if got := s.gets(t, s.stranger, "https://"+billing+path); slices.Contains([]int{0, http.StatusOK, http.StatusUnauthorized}, got.status) {
			t.Errorf("%s answers a stranger with %d: %.100s", path, got.status, got.body)
		}
	}
	if got := s.gets(t, s.colleague, "https://"+billing+"/admin/"); got.status != http.StatusOK || got.body != page {
		t.Errorf("staff get %d at /admin/", got.status)
	}
	if got := s.gets(t, s.colleague, "https://"+billing+"/api/v1/admin/session"); got.status != http.StatusUnauthorized {
		t.Errorf("staff who have not signed in get %d from the API", got.status)
	}
	// What payment providers send gets through to BillCycle, which finds
	// nothing signed in this one.
	got := s.tries(t, s.stranger, "POST", "https://"+billing+"/api/v1/webhooks/stripe", "--header", "Stripe-Signature: t=1,v1=0", "--data", "{}")
	if !got.isJSON() || got.status == http.StatusForbidden {
		t.Errorf("a payment provider gets %d: %.100s", got.status, got.body)
	}
}

// saysWhoAsks: BillCycle has the address that each visitor came from, and
// nobody can have it believe another.
func (s *site) saysWhoAsks(t *testing.T) {
	t.Helper()
	for _, who := range []visitor{s.stranger, s.colleague} {
		path := "/api/v1/portal/from-" + strings.ReplaceAll(who.address, ".", "-")
		s.gets(t, who, "https://"+billing+path, "--header", "X-Forwarded-For: 192.0.2.66", "--header", "X-Real-IP: 192.0.2.66", "--header", "Forwarded: for=192.0.2.66")
		until(t, "BillCycle's log of "+path, func() error {
			if from := s.logged(t, path); from != who.address {
				return fmt.Errorf("it says %q of %s", from, who.address)
			}
			return nil
		})
	}
}

// logged is the address that BillCycle's log has for the last who asked for
// something.
func (s *site) logged(t *testing.T, path string) string {
	t.Helper()
	address := ""
	for line := range strings.Lines(docker(t, "logs", "--tail", "100", s.app)) {
		var said struct {
			Address string `json:"client_ip"`
		}
		if strings.Contains(line, path) && json.Unmarshal([]byte(line), &said) == nil {
			address = said.Address
		}
	}
	return address
}

// compresses: scripts, for whoever takes them so, and never an answer of the
// API, which has secrets in it beside what a visitor wrote.
func (s *site) compresses(t *testing.T) {
	t.Helper()
	script := regexp.MustCompile(`/assets/[^"]+\.js`).FindString(s.itself(billing, "/", 8080).body)
	size := []string{"--output", "/dev/null", "--dump-header", "-", "--write-out", "%{size_download}"}
	whole := s.gets(t, s.stranger, "https://"+billing+script, size...)
	small := s.gets(t, s.stranger, "https://"+billing+script, append(size, "--header", "Accept-Encoding: gzip")...)
	full, _ := strconv.Atoi(whole.body)
	less, _ := strconv.Atoi(small.body)
	if small.header.Get("Content-Encoding") != "gzip" || !strings.Contains(strings.ToLower(strings.Join(small.header.Values("Vary"), ",")), "accept-encoding") || less*2 > full {
		t.Errorf("%s is %d bytes, and compressed %d, with %v", script, full, less, small.header)
	}
	if how := whole.header.Get("Content-Encoding"); how != "" {
		t.Errorf("it is in %s for somebody who did not ask for that", how)
	}
	if got := s.gets(t, s.stranger, "https://"+billing+"/api/v1/portal/session", "--header", "Accept-Encoding: gzip"); got.header.Get("Content-Encoding") != "" {
		t.Errorf("an answer of the API is in %s", got.header.Get("Content-Encoding"))
	}
}

// signsIn makes the first Admin, as somebody on the staff's network, and signs
// them in. It is what they send with everything from then on.
func (s *site) signsIn(t *testing.T, address string) []string {
	t.Helper()
	as := []string{"--header", "Origin: " + address, "--header", "Sec-Fetch-Site: same-origin", "--cookie", s.cookies, "--cookie-jar", s.cookies}
	steps := [][2]string{
		{"/api/v1/admin/setup", `{"name":"Dana Reyes","username":"dana","email":"dana@harborpine.example","password":"Kestrel-Lantern-47-Quay"}`},
		{"/api/v1/admin/sessions", `{"username":"dana","password":"Kestrel-Lantern-47-Quay"}`},
	}
	for _, step := range steps {
		got := s.tries(t, s.colleague, "POST", address+step[0], append(as, "--header", "Content-Type: application/json", "--data", step[1])...)
		if got.status != http.StatusOK && got.status != http.StatusCreated {
			t.Fatalf("%s answers %d: %.200s %s", step[0], got.status, got.body, got.trouble)
		}
	}
	if got := s.gets(t, s.colleague, address+"/api/v1/admin/session", as...); got.status != http.StatusOK {
		t.Errorf("who has signed in is not: %d", got.status)
	}
	return as
}

// imports sends a file to import. None that is sent here is an archive, which is
// BillCycle's to say, and not the proxy's.
func (s *site) imports(t *testing.T, as []string, file string, more ...string) answer {
	t.Helper()
	return s.tries(t, s.colleague, "POST", "https://"+billing+"/api/v1/admin/imports",
		slices.Concat(as, more, []string{"--form", "source=file", "--form", "file=@/files/" + file})...)
}

// takesImports: a file as large as one may be arrives whole, and a larger one
// does not. Nor does what another site has the browser of whoever is signed in
// send.
func (s *site) takesImports(t *testing.T, as []string) {
	t.Helper()
	if got := s.imports(t, as, "largest.zip"); !got.isJSON() || got.status == http.StatusRequestEntityTooLarge {
		t.Errorf("a file of 64 MiB gets %d: %.200s %s", got.status, got.body, got.trouble)
	}
	// BillCycle says so before it has all of it, which a proxy that is still
	// sending may take for a fault of BillCycle's, or for the end.
	if got := s.imports(t, as, "larger.zip"); got.status/100 == 2 {
		t.Errorf("a file of 70 MiB is taken: %.200s", got.body)
	}
	got := s.tries(t, s.colleague, "DELETE", "https://"+billing+"/api/v1/admin/sessions/current", "--cookie", s.cookies,
		"--header", "Origin: https://elsewhere.example", "--header", "Sec-Fetch-Site: cross-site")
	if got.status != http.StatusForbidden {
		t.Errorf("another site signs them out: %d", got.status)
	}
}

// sendsSlowly has a file arrive for longer than the minute a proxy waits when
// it is told nothing, while the rest goes on, and waits for the end of it.
func (s *site) sendsSlowly(t *testing.T, as []string) (arrives func()) {
	t.Helper()
	done := make(chan answer, 1)
	go func() { done <- s.imports(t, as, "slow.zip", "--limit-rate", "100K") }()
	return func() {
		t.Helper()
		if got := <-done; !got.isJSON() {
			t.Errorf("a file that takes 70 seconds gets %d: %.200s %s", got.status, got.body, got.trouble)
		}
	}
}

// outlivesRestart: visitors are back once BillCycle is, and one whose proxy
// keeps them waiting for it meets nothing of it.
func (s *site) outlivesRestart(t *testing.T, waits bool) {
	t.Helper()
	gone := make(chan error, 1)
	go func() {
		time.Sleep(time.Second)
		gone <- errors.Join(command("docker", "stop", s.app).Run(), command("docker", "start", s.app).Run())
	}()
	missed, last := 0, 0
	for end := time.Now().Add(8 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if last = s.gets(t, s.stranger, "https://"+billing+"/health", "--max-time", "9").status; last != http.StatusOK {
			missed++
		}
	}
	if err := <-gone; err != nil {
		t.Fatal(err)
	}
	if last != http.StatusOK || (waits && missed > 0) {
		t.Errorf("after a restart it answers %d, and %d asked in vain", last, missed)
	}
}

// keepsAdminApart: admin is at its own address, for staff alone, and no longer
// at the customers'.
func (s *site) keepsAdminApart(t *testing.T) {
	t.Helper()
	public, own := "https://"+billing, "https://"+admin
	page := s.itself(admin, "/", 8081).body
	if got := s.gets(t, s.colleague, own+"/"); got.status != http.StatusOK || got.body != page || page == "" {
		t.Errorf("staff get %d at its own address: %s", got.status, got.trouble)
	}
	if got := s.gets(t, s.colleague, own+"/api/v1/admin/session"); got.status != http.StatusUnauthorized {
		t.Errorf("and %d from the API", got.status)
	}
	for _, path := range []string{"/", "/health", "/api/v1/admin/setup", "/x/../"} {
		if got := s.gets(t, s.stranger, own+path); got.status != http.StatusForbidden {
			t.Errorf("a stranger gets %d at %s", got.status, path)
		}
	}
	got := s.gets(t, s.stranger, "http://"+admin+"/")
	if to := got.header.Get("Location"); (got.status != 301 && got.status != 308) || to != own+"/" {
		t.Errorf("http answers %d there, and leads to %q", got.status, to)
	}
	if got := s.gets(t, s.colleague, public+"/admin/"); got.body == page || strings.Contains(got.body, "admin-base") || got.status == 0 {
		t.Errorf("admin is at the customers' address still: %d", got.status)
	}
	if got := s.gets(t, s.colleague, public+"/api/v1/admin/session"); got.status != http.StatusNotFound {
		t.Errorf("and its API: %d", got.status)
	}
	if got := s.gets(t, s.stranger, public+"/"); got.status != http.StatusOK {
		t.Errorf("customers get %d", got.status)
	}
	if got := s.gets(t, s.stranger, public+"/metrics"); got.status != http.StatusForbidden {
		t.Errorf("and %d at /metrics", got.status)
	}
	s.signsIn(t, own)
	until(t, "BillCycle's log of who signed in", func() error {
		if from := s.logged(t, "/api/v1/admin/sessions"); from != s.colleague.address {
			return fmt.Errorf("it says %q", from)
		}
		return nil
	})
}

// secret is a key for a BillCycle to seal its secrets with.
func secret() string {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	return fmt.Sprintf("%x", key)
}

// certificates makes an authority and has it sign for both names, in the files
// that the examples name, and a beginning for Caddy's, which gets one of its
// own unless told otherwise.
func certificates(t *testing.T, folder string) {
	t.Helper()
	key := func() *ecdsa.PrivateKey {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	signed := func(what, by *x509.Certificate, whose *ecdsa.PrivateKey, with *ecdsa.PrivateKey) []byte {
		der, err := x509.CreateCertificate(rand.Reader, what, by, &whose.PublicKey, with)
		if err != nil {
			t.Fatal(err)
		}
		return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	}
	from, to := time.Now().Add(-time.Hour), time.Now().Add(48*time.Hour)
	authority, its := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "An authority"}, NotBefore: from, NotAfter: to,
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}, key()
	write(t, filepath.Join(folder, "authority.pem"), signed(authority, authority, its, its))
	for i, name := range []string{billing, admin} {
		mine := key()
		certificate := signed(&x509.Certificate{SerialNumber: big.NewInt(int64(i) + 2), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name},
			NotBefore: from, NotAfter: to, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}, authority, mine, its)
		der, err := x509.MarshalPKCS8PrivateKey(mine)
		if err != nil {
			t.Fatal(err)
		}
		private := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
		write(t, filepath.Join(folder, name, "fullchain.pem"), certificate)
		write(t, filepath.Join(folder, name, "privkey.pem"), private)
		write(t, filepath.Join(folder, "haproxy", name+".pem"), append(certificate, private...))
	}
	write(t, filepath.Join(folder, "Caddyfile"), []byte("{\n\tlocal_certs\n\tskip_install_trust\n}\nimport /etc/caddy/example\n"))
}

// write makes a file that whoever runs in a container can read.
func write(t *testing.T, file string, content []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, content, 0o644); err != nil {
		t.Fatal(err)
	}
}
