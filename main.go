// WLH (web local host) — локальный запуск сайтов и ботов: процессы + HTTPS-прокси по доменам.
// Один бинарник, только стандартная библиотека.
package main

import (
	"bufio"
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"maps"
	"math/big"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	webview "github.com/webview/webview_go"
)

//go:embed index.html
var indexHTML []byte

type Site struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Project string `json:"project"` // проекты — просто группы сайтов по имени
	Dir     string `json:"dir"`
	Command string `json:"command"`
	Domain  string `json:"domain"` // пусто — без домена (бот, воркер)
	Port    int    `json:"port"`   // 0 — без порта
	Enabled bool   `json:"enabled"`
	Runtime string `json:"runtime"` // формула Homebrew (php@8.3, node@22, postgresql@17); пусто — что найдётся в PATH
	Kind    string `json:"kind"`    // пусто — сайт или своя команда; иначе ключ из engines (база данных)
	// Password — пароль главного пользователя базы (postgres, root; у Redis — общий). Пусто — вход без пароля.
	// Хранится открыто в sites.json (права 600): это локальная база для разработки, пароль нужен интерфейсу для примеров подключения.
	Password string `json:"password"`
}

// engines: базы данных — те же управляемые процессы, только команду и папку данных задаёт Lokal.
// Команда выполняется в папке данных; при первом запуске создаёт в ней кластер.
// shortcut: используются СУБД, уже установленные на компьютере (Homebrew); свои сборки не скачиваем.
var engines = map[string]struct{ Title, Bin, Command string }{
	"postgres": {"PostgreSQL", "postgres", `[ -f PG_VERSION ] || initdb -D . -U postgres --auth=trust -E UTF8 && exec postgres -D . -p $PORT -c listen_addresses=127.0.0.1`},
	"mysql":    {"MySQL", "mysqld", `[ -d mysql ] || mysqld --initialize-insecure --datadir="$PWD" && exec mysqld --datadir="$PWD" --port=$PORT --bind-address=127.0.0.1 --socket="$PWD/mysql.sock" --mysqlx=OFF`},
	"redis":    {"Redis", "redis-server", `exec redis-server --port $PORT --bind 127.0.0.1 --dir .`},
	"mongo":    {"MongoDB", "mongod", `exec mongod --dbpath . --port $PORT --bind_ip 127.0.0.1`},
}

// prepareDB заполняет у базы команду и папку данных (в ~/.lokal/db/<id>) и проверяет, что СУБД установлена.
func prepareDB(s *Site) error {
	e, ok := engines[s.Kind]
	if !ok {
		return errors.New("Неизвестный тип базы данных")
	}
	if s.Runtime != "" {
		if formulaKind(s.Runtime) != s.Kind || !installed(s.Runtime) {
			return fmt.Errorf("%s не установлен — поставьте его в настройках, на вкладке «Среды»", s.Runtime)
		}
	} else if _, err := exec.LookPath(e.Bin); err != nil {
		return fmt.Errorf("%s не установлен: команда %s не найдена", e.Title, e.Bin)
	}
	if s.Port == 0 {
		return errors.New("Укажите порт базы данных")
	}
	s.Command, s.Domain = e.Command, ""
	if s.Kind == "redis" && s.Password != "" {
		s.Command += " --requirepass " + s.Password // набор символов пароля ограничен passRe, кавычки не нужны
	}
	s.Dir = filepath.Join(dataDir, "db", s.ID)
	return os.MkdirAll(s.Dir, 0o700)
}

type proc struct {
	cmd      *exec.Cmd     // nil — остановлен
	done     chan struct{} // закрывается при завершении cmd
	log      []string
	stopping bool // остановку запросили мы — выход с ошибкой не считается падением
	crashed  bool
}

var (
	mu        sync.Mutex // защищает всё ниже
	sites     []*Site
	procs     = map[string]*proc{}
	leafs     = map[string]*tls.Certificate{}
	proxyErrs []string
	trusted   bool

	dataDir   string
	uiPort    = envInt("LOKAL_UI_PORT", 7777)
	httpPort  = envInt("LOKAL_HTTP_PORT", 80)
	httpsPort = envInt("LOKAL_HTTPS_PORT", 443)
	caCert    *x509.Certificate
	caKey     *ecdsa.PrivateKey
)

func envInt(key string, def int) int {
	if n, err := strconv.Atoi(os.Getenv(key)); err == nil {
		return n
	}
	return def
}

// ---------- сайты ----------

var domainRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

// validate чистит поля сайта и проверяет их; others — остальные сайты.
func validate(s *Site, others []*Site) error {
	s.Name = strings.TrimSpace(s.Name)
	s.Dir = strings.TrimSpace(s.Dir)
	s.Command = strings.TrimSpace(s.Command)
	s.Domain = strings.ToLower(strings.TrimSpace(s.Domain))
	if s.Project = strings.TrimSpace(s.Project); s.Project == "" {
		s.Project = "Общий"
	}
	if s.Name == "" {
		return errors.New("Укажите название")
	}
	if s.Runtime != "" && !installed(s.Runtime) {
		return fmt.Errorf("%s не установлен — поставьте его в настройках, на вкладке «Среды»", s.Runtime)
	}
	if s.Command == "" {
		return errors.New("Укажите команду запуска")
	}
	if st, err := os.Stat(s.Dir); !filepath.IsAbs(s.Dir) || err != nil || !st.IsDir() {
		return errors.New("Папка не найдена: " + s.Dir)
	}
	if s.Port < 0 || s.Port > 65535 {
		return errors.New("Порт должен быть числом 1–65535")
	}
	// порт сайта внутренний: наружу сайт отдаёт прокси. Порты до 1024 macOS без прав администратора не даёт.
	if s.Port != 0 && (s.Port < 1024 || s.Port == uiPort || s.Port == httpPort || s.Port == httpsPort) {
		return fmt.Errorf("Порт %d занять нельзя — выберите другой от 1024, например 8001. По домену сайт всё равно открывается без порта: его отдаёт WLH", s.Port)
	}
	if s.Domain != "" {
		if !domainRe.MatchString(s.Domain) || len(s.Domain) > 253 {
			return errors.New("Некорректный домен")
		}
		if s.Port == 0 {
			return errors.New("Для домена нужен порт, на котором слушает сайт")
		}
	}
	for _, o := range others {
		if s.Domain != "" && o.Domain == s.Domain {
			return errors.New("Домен уже занят другим сайтом")
		}
		if s.Port != 0 && o.Port == s.Port {
			return errors.New("Порт уже занят другим сайтом")
		}
	}
	return nil
}

// Среды (PHP, Node, СУБД) ставит Homebrew: у него есть версии и он сам следит за зависимостями.
// shortcut: без Homebrew установка недоступна, свои сборки не скачиваем; MongoDB нет в основном репозитории — её ставят вручную.
var (
	brewBin   string // пусто — Homebrew не найден
	formulaRe = regexp.MustCompile(`^(php|node|postgresql|mysql|redis)(@[0-9.]+)?$`)
	formulae  []string // что Homebrew умеет ставить; заполняется в фоне
	brewBusy  string   // формула, которая ставится сейчас
	brewLog   []string
)

func findBrew() {
	for _, p := range []string{"/opt/homebrew/bin/brew", "/usr/local/bin/brew"} {
		if _, err := os.Stat(p); err == nil {
			brewBin = p
			// приложение, запущенное не из терминала, не видит Homebrew в PATH — добавляем сами
			os.Setenv("PATH", filepath.Dir(p)+":"+filepath.Join(filepath.Dir(filepath.Dir(p)), "sbin")+":"+os.Getenv("PATH"))
			return
		}
	}
}

// optDir — папка установленной формулы; у версий с @ программы лежат только здесь, в PATH их нет.
func optDir(formula string) string {
	return filepath.Join(filepath.Dir(filepath.Dir(brewBin)), "opt", formula)
}

func installed(formula string) bool {
	if brewBin == "" || !formulaRe.MatchString(formula) {
		return false
	}
	_, err := os.Stat(optDir(formula))
	return err == nil
}

// formulaKind: php, node или ключ из engines.
func formulaKind(formula string) string {
	name, _, _ := strings.Cut(formula, "@")
	if name == "postgresql" {
		return "postgres"
	}
	return name
}

func loadFormulae() {
	if brewBin == "" {
		return
	}
	out, _ := exec.Command(brewBin, "search", "/"+formulaRe.String()+"/").Output()
	var list []string
	for _, f := range strings.Fields(string(out)) {
		if formulaRe.MatchString(f) {
			list = append(list, f)
		}
	}
	if len(list) == 0 { // нет сети — показываем хотя бы уже установленное
		ents, _ := os.ReadDir(optDir(""))
		for _, e := range ents {
			if formulaRe.MatchString(e.Name()) {
				list = append(list, e.Name())
			}
		}
	}
	mu.Lock()
	if len(list) > 0 {
		formulae = list
	}
	mu.Unlock()
}

// Цвет проекта: при первом появлении случайный из палитры, дальше — какой выберет пользователь. Хранится в colors.json.
var (
	colors  = map[string]string{}
	palette = []string{"#FF7A1A", "#FFD21F", "#3DDC84", "#2EC5FF", "#7C6CFF", "#FF4FA3", "#00D5B0", "#B6F23C"}
	colorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// pickColor выбирает случайный цвет палитры, по возможности ещё не занятый другим проектом.
func pickColor() string {
	used := map[string]bool{}
	for _, c := range colors {
		used[c] = true
	}
	free := []string{}
	for _, c := range palette {
		if !used[c] {
			free = append(free, c)
		}
	}
	if len(free) == 0 {
		free = palette
	}
	b := []byte{0}
	rand.Read(b)
	return free[int(b[0])%len(free)]
}

func saveColors() {
	b, _ := json.MarshalIndent(colors, "", "  ")
	if err := os.WriteFile(filepath.Join(dataDir, "colors.json"), b, 0o600); err != nil {
		log.Println("не удалось сохранить colors.json:", err)
	}
}

func saveSites() {
	b, _ := json.MarshalIndent(sites, "", "  ")
	if err := os.WriteFile(filepath.Join(dataDir, "sites.json"), b, 0o600); err != nil {
		log.Println("не удалось сохранить sites.json:", err)
	}
}

func siteByID(id string) *Site {
	for _, s := range sites {
		if s.ID == id {
			return s
		}
	}
	return nil
}

// siteByHost: точное совпадение домена или поддомен (api.site.test -> site.test).
func siteByHost(host string) *Site {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.ToLower(host)
	var sub *Site
	for _, s := range sites {
		if s.Domain == "" {
			continue
		}
		if s.Domain == host {
			return s
		}
		if strings.HasSuffix(host, "."+s.Domain) {
			sub = s
		}
	}
	return sub
}

// ---------- процессы (mu должен быть захвачен) ----------

func (p *proc) add(text string) {
	for _, l := range strings.Split(text, "\n") {
		if l != "" {
			p.log = append(p.log, l)
		}
	}
	if n := len(p.log); n > 500 {
		p.log = p.log[n-500:]
	}
}

type logWriter struct{ p *proc }

func (w logWriter) Write(b []byte) (int, error) {
	mu.Lock()
	w.p.add(string(b))
	mu.Unlock()
	return len(b), nil
}

func startSite(s *Site) {
	p := procs[s.ID]
	if p == nil {
		p = &proc{}
		procs[s.ID] = p
	}
	if p.cmd != nil {
		return
	}
	cmd := exec.Command("/bin/sh", "-c", s.Command)
	cmd.Dir = s.Dir
	cmd.Env = os.Environ()
	if installed(s.Runtime) { // последний PATH побеждает
		cmd.Env = append(cmd.Env, "PATH="+optDir(s.Runtime)+"/bin:"+optDir(s.Runtime)+"/sbin:"+os.Getenv("PATH"))
	}
	if s.Port != 0 {
		cmd.Env = append(cmd.Env, "PORT="+strconv.Itoa(s.Port))
	}
	// своя группа процессов, чтобы остановка убивала и дочерние (npm -> node и т.п.)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdout, cmd.Stderr = logWriter{p}, logWriter{p}
	p.add("$ " + s.Command)
	p.stopping, p.crashed = false, false
	if err := cmd.Start(); err != nil {
		p.add("Ошибка запуска: " + err.Error())
		p.crashed = true
		return
	}
	done := make(chan struct{})
	p.cmd, p.done = cmd, done
	go func() {
		err := cmd.Wait()
		mu.Lock()
		if err != nil {
			p.add("— процесс завершён: " + err.Error())
		} else {
			p.add("— процесс завершён")
		}
		p.crashed = err != nil && !p.stopping
		p.cmd = nil
		mu.Unlock()
		close(done)
	}()
}

func stopSite(id string) {
	if p := procs[id]; p != nil && p.cmd != nil {
		p.stopping = true
		syscall.Kill(-p.cmd.Process.Pid, syscall.SIGTERM)
	}
}

// ---------- пароль базы ----------

// passRe: пароль попадает в SQL, в аргументы команд и в адрес подключения, поэтому только безопасные символы.
var passRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{0,64}$`)

// dbTool запускает клиент СУБД той же версии, что и сервер базы, и подаёт ему текст на вход.
func dbTool(s *Site, env []string, stdin, name string, args ...string) error {
	if installed(s.Runtime) {
		name = filepath.Join(optDir(s.Runtime), "bin", name)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdin = strings.NewReader(stdin)
	if out, err := cmd.CombinedOutput(); err != nil {
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		return fmt.Errorf("Не удалось сменить пароль: %s", cmp.Or(lines[len(lines)-1], err.Error()))
	}
	return nil
}

// pgHBA включает или выключает проверку пароля для подключений по сети.
// Локальный сокет остаётся без пароля: через него WLH меняет пароль, даже если старый забыт.
func pgHBA(dir string, withPassword bool) error {
	path := filepath.Join(dir, "pg_hba.conf")
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	method := "trust"
	if withPassword {
		method = "scram-sha-256"
	}
	lines := strings.Split(string(b), "\n")
	for i, l := range lines {
		if f := strings.Fields(l); len(f) >= 5 && f[0] == "host" {
			lines[i] = strings.Join(append(f[:len(f)-1], method), "\t")
		}
	}
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600)
}

// setDBPassword меняет пароль главного пользователя в самой СУБД и запоминает его.
func setDBPassword(s *Site, pw string, running bool) error {
	if !passRe.MatchString(pw) {
		return errors.New("В пароле допустимы латинские буквы, цифры и знаки _ . - (до 64 символов)")
	}
	port := strconv.Itoa(s.Port)
	switch s.Kind {
	case "postgres":
		if !running {
			return errors.New("Запустите базу, чтобы сменить пароль")
		}
		sql := "ALTER USER postgres PASSWORD NULL;"
		if pw != "" {
			sql = "SET password_encryption = 'scram-sha-256'; ALTER USER postgres PASSWORD '" + pw + "';"
		}
		psql := func(q string) error {
			return dbTool(s, nil, q, "psql", "-h", "/tmp", "-p", port, "-U", "postgres", "-d", "postgres", "-q", "-v", "ON_ERROR_STOP=1")
		}
		if err := psql(sql); err != nil {
			return err
		}
		if err := pgHBA(s.Dir, pw != ""); err != nil {
			return fmt.Errorf("Пароль задан, но не удалось включить его проверку: %w", err)
		}
		if err := psql("SELECT pg_reload_conf();"); err != nil {
			return err
		}
	case "mysql":
		if !running {
			return errors.New("Запустите базу, чтобы сменить пароль")
		}
		if err := dbTool(s, []string{"MYSQL_PWD=" + s.Password}, "ALTER USER 'root'@'localhost' IDENTIFIED BY '"+pw+"';", "mysql", "-uroot", "-h127.0.0.1", "-P"+port); err != nil {
			return err
		}
	case "redis": // остановленной базе пароль просто попадёт в команду запуска
		if running {
			var env []string
			if s.Password != "" {
				env = []string{"REDISCLI_AUTH=" + s.Password}
			}
			if err := dbTool(s, env, "", "redis-cli", "-h", "127.0.0.1", "-p", port, "CONFIG", "SET", "requirepass", pw); err != nil {
				return err
			}
		}
	default:
		return errors.New("Для этой СУБД смена пароля из WLH не поддерживается")
	}
	s.Password = pw
	return prepareDB(s)
}

// ---------- .env ----------

var envExamples = []string{".env.example", ".env.dist", ".env.sample"}

// envExample возвращает имя файла-примера в папке сайта или "".
func envExample(dir string) string {
	for _, n := range envExamples {
		if st, err := os.Stat(filepath.Join(dir, n)); err == nil && st.Mode().IsRegular() {
			return n
		}
	}
	return ""
}

func readEnv(dir string) (map[string]any, error) {
	out := map[string]any{"exists": false, "content": "", "example": envExample(dir)}
	b, err := os.ReadFile(filepath.Join(dir, ".env"))
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, fmt.Errorf("Не удалось прочитать .env: %w", err)
	}
	out["exists"], out["content"] = true, string(b)
	return out, nil
}

// writeEnv пишет через временный файл: оборванная запись не оставит сайт с половиной настроек.
func writeEnv(dir, content string) error {
	path, mode := filepath.Join(dir, ".env"), os.FileMode(0o600) // в .env лежат пароли — новый файл виден только владельцу
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	tmp := path + ".wlh-tmp"
	if err := os.WriteFile(tmp, []byte(content), mode); err != nil {
		return fmt.Errorf("Не удалось сохранить .env: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("Не удалось сохранить .env: %w", err)
	}
	return nil
}

// createEnv копирует пример в .env и никогда не затирает существующий файл.
func createEnv(dir string) error {
	ex := envExample(dir)
	if ex == "" {
		return errors.New("В папке сайта нет .env.example")
	}
	b, err := os.ReadFile(filepath.Join(dir, ex))
	if err != nil {
		return fmt.Errorf("Не удалось прочитать %s: %w", ex, err)
	}
	f, err := os.OpenFile(filepath.Join(dir, ".env"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return errors.New("Файл .env уже есть")
	}
	if err != nil {
		return fmt.Errorf("Не удалось создать .env: %w", err)
	}
	defer f.Close()
	_, err = f.Write(b)
	return err
}

// ---------- сертификаты ----------

func serial() *big.Int {
	n, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	return n
}

func loadCA() error {
	crtPath, keyPath := filepath.Join(dataDir, "ca.crt"), filepath.Join(dataDir, "ca.key")
	if _, err := os.Stat(crtPath); err == nil {
		// существующий CA не перевыпускаем молча: он может быть уже добавлен в доверенные
		pair, err := tls.LoadX509KeyPair(crtPath, keyPath)
		if err != nil {
			return fmt.Errorf("не удалось прочитать CA в %s: %w", dataDir, err)
		}
		caKey = pair.PrivateKey.(*ecdsa.PrivateKey)
		caCert, err = x509.ParseCertificate(pair.Certificate[0])
		return err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	tpl := &x509.Certificate{
		SerialNumber: serial(),
		Subject:      pkix.Name{CommonName: "Lokal Local CA", Organization: []string{"Lokal"}},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(10, 0, 0),
		IsCA:         true, BasicConstraintsValid: true, MaxPathLenZero: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return err
	}
	keyDer, _ := x509.MarshalECPrivateKey(key)
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDer}), 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(crtPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		return err
	}
	caKey = key
	caCert, err = x509.ParseCertificate(der)
	return err
}

// certFor выпускает сертификат только для настроенных доменов; хранит в памяти.
func certFor(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	mu.Lock()
	defer mu.Unlock()
	s := siteByHost(hello.ServerName)
	if s == nil {
		return nil, errors.New("домен не настроен: " + hello.ServerName)
	}
	if c := leafs[s.Domain]; c != nil && time.Until(c.Leaf.NotAfter) > 24*time.Hour {
		return c, nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	tpl := &x509.Certificate{
		SerialNumber: serial(),
		Subject:      pkix.Name{CommonName: s.Domain},
		DNSNames:     []string{s.Domain, "*." + s.Domain},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(0, 0, 397), // браузеры отклоняют серверные сертификаты длиннее ~13 месяцев
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, caCert, &key.PublicKey, caKey)
	if err != nil {
		return nil, err
	}
	leaf, _ := x509.ParseCertificate(der)
	c := &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}
	leafs[s.Domain] = c
	return c, nil
}

// ---------- прокси ----------

func isLoopback(r *http.Request) bool {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func proxyHandler(w http.ResponseWriter, r *http.Request) {
	if !isLoopback(r) {
		http.Error(w, "WLH: только локальные соединения", http.StatusForbidden)
		return
	}
	mu.Lock()
	s := siteByHost(r.Host)
	var name string
	var port int
	if s != nil {
		name, port = s.Name, s.Port
	}
	mu.Unlock()
	if s == nil {
		http.Error(w, "WLH: домен не настроен", http.StatusNotFound)
		return
	}
	// localhost, а не 127.0.0.1: dev-серверы (vite) часто слушают только ::1
	target := &url.URL{Scheme: "http", Host: "localhost:" + strconv.Itoa(port)}
	(&httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.SetXForwarded()
			pr.Out.Host = pr.In.Host
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, fmt.Sprintf("WLH: «%s» не отвечает на порту %d. Запустите сайт.", name, port), http.StatusBadGateway)
		},
	}).ServeHTTP(w, r)
}

func redirectHandler(w http.ResponseWriter, r *http.Request) {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if httpsPort != 443 {
		host += ":" + strconv.Itoa(httpsPort)
	}
	http.Redirect(w, r, "https://"+host+r.URL.RequestURI(), http.StatusMovedPermanently)
}

// macOS разрешает порты <1024 без root только на всех интерфейсах,
// поэтому слушаем всё, а не-локальные соединения отбрасывает isLoopback.
func startProxy() {
	listen := func(port int, serve func(net.Listener) error) {
		ln, err := net.Listen("tcp", ":"+strconv.Itoa(port))
		if err != nil {
			mu.Lock()
			proxyErrs = append(proxyErrs, fmt.Sprintf("Порт %d недоступен: %v", port, err))
			mu.Unlock()
			return
		}
		go serve(ln)
	}
	tlsSrv := &http.Server{Handler: http.HandlerFunc(proxyHandler), TLSConfig: &tls.Config{GetCertificate: certFor}, ErrorLog: log.New(discardHandshakeNoise{}, "", 0)}
	listen(httpsPort, func(ln net.Listener) error { return tlsSrv.ServeTLS(ln, "", "") })
	listen(httpPort, func(ln net.Listener) error {
		return http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isLoopback(r) {
				redirectHandler(w, r)
			}
		}))
	})
}

// пока CA не доверенный, браузер рвёт каждое рукопожатие — не засоряем этим терминал
type discardHandshakeNoise struct{}

func (discardHandshakeNoise) Write(b []byte) (int, error) {
	if !strings.Contains(string(b), "TLS handshake error") {
		os.Stderr.Write(b)
	}
	return len(b), nil
}

// ---------- API и интерфейс ----------

func run(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		if text == "" {
			text = err.Error()
		}
		return "", errors.New(text)
	}
	return text, nil
}

func resolvesLocally(domain string) bool {
	if strings.HasSuffix(domain, ".localhost") {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	addrs, _ := net.DefaultResolver.LookupHost(ctx, domain)
	for _, a := range addrs {
		if ip := net.ParseIP(a); ip != nil && ip.IsLoopback() {
			return true
		}
	}
	return false
}

// siteStatus: «работает» только когда процесс жив и порт (если он есть) принимает соединения.
func siteStatus(alive, crashed, listening bool) string {
	switch {
	case alive && listening:
		return "running"
	case alive:
		return "starting"
	case crashed:
		return "crashed"
	}
	return "stopped"
}

func listening(port int) bool {
	c, err := net.DialTimeout("tcp", "localhost:"+strconv.Itoa(port), 150*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

var trustChecked time.Time

func checkTrust() bool {
	mu.Lock()
	t := trusted
	recent := time.Since(trustChecked) < 10*time.Second // не запускаем security на каждый опрос
	if !recent {
		trustChecked = time.Now()
	}
	mu.Unlock()
	if !t && !recent {
		_, err := run("security", "verify-cert", "-c", filepath.Join(dataDir, "ca.crt"))
		t = err == nil
		mu.Lock()
		trusted = t
		mu.Unlock()
	}
	return t
}

type siteView struct {
	Site
	Running  bool   `json:"running"`
	Resolves bool   `json:"resolves"`
	Status   string `json:"status"` // running | starting | stopped | crashed
	Error    string `json:"error"`  // последняя строка вывода упавшего процесса
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, err error) {
	reply(w, status, map[string]string{"error": err.Error()})
}

var stopAll func() // останавливает все процессы и завершает программу

// withSite находит сайт из пути и вызывает fn под mu.
func withSite(fn func(s *Site) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		s := siteByID(r.PathValue("id"))
		if s == nil {
			mu.Unlock()
			fail(w, http.StatusNotFound, errors.New("Сайт не найден"))
			return
		}
		out, err := fn(s)
		mu.Unlock()
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		reply(w, http.StatusOK, out)
	}
}

// setRunning запускает или останавливает сайт и запоминает это до следующего запуска WLH. Вызывается под mu.
func setRunning(s *Site, on bool) {
	p := procs[s.ID]
	alive := p != nil && p.cmd != nil
	if on && !alive {
		startSite(s)
	} else if !on && alive {
		stopSite(s.ID)
	}
	s.Enabled = on
	saveSites()
}

func setEnabled(on bool) http.HandlerFunc {
	return withSite(func(s *Site) (any, error) {
		setRunning(s, on)
		return struct{}{}, nil
	})
}

func routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(indexHTML)
	})
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		views := make([]siteView, len(sites))
		for i, s := range sites {
			p := procs[s.ID]
			v := siteView{Site: *s, Running: p != nil && p.cmd != nil, Resolves: true}
			crashed := p != nil && p.crashed
			if crashed && len(p.log) >= 2 {
				v.Error = p.log[len(p.log)-2] // последняя строка перед «— процесс завершён»
			}
			v.Status = siteStatus(v.Running, crashed, false)
			views[i] = v
		}
		fresh := false
		for _, s := range sites {
			name := s.Project
			if name == "" {
				name = "Общий"
			}
			if colors[name] == "" {
				colors[name], fresh = pickColor(), true
			}
		}
		if fresh {
			saveColors()
		}
		cols := maps.Clone(colors)
		type runtimeView struct {
			Formula string `json:"formula"`
			Kind    string `json:"kind"`
			Version string `json:"version"` // пусто — не установлен
		}
		rts := []runtimeView{}
		for _, f := range formulae {
			v := runtimeView{Formula: f, Kind: formulaKind(f)}
			if link, err := os.Readlink(optDir(f)); err == nil {
				v.Version = filepath.Base(link)
			}
			rts = append(rts, v)
		}
		busy, blog := brewBusy, append([]string{}, brewLog...)
		upd, upding := latest, updating
		errs := append([]string{}, proxyErrs...)
		mu.Unlock()
		for i := range views { // DNS и проверка порта — вне блокировки
			v := &views[i]
			if v.Domain != "" {
				v.Resolves = resolvesLocally(v.Domain)
			}
			if v.Running && (v.Port == 0 || listening(v.Port)) {
				v.Status = "running"
			}
		}
		found := map[string]bool{}
		for k, e := range engines {
			_, err := exec.LookPath(e.Bin)
			found[k] = err == nil
		}
		reply(w, http.StatusOK, map[string]any{"colors": cols, "brew": brewBin != "", "runtimes": rts, "installing": busy, "installLog": blog, "engines": found, "sites": views, "proxyErrors": errs, "caTrusted": checkTrust(), "httpsPort": httpsPort, "dataDir": dataDir, "version": version, "update": upd, "updating": upding, "canUpdate": appBundle() != ""})
	})
	mux.HandleFunc("POST /api/sites", func(w http.ResponseWriter, r *http.Request) {
		var in Site
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			fail(w, http.StatusBadRequest, errors.New("Некорректные данные"))
			return
		}
		mu.Lock()
		defer mu.Unlock()
		existing := siteByID(in.ID)
		var others []*Site
		for _, s := range sites {
			if s != existing {
				others = append(others, s)
			}
		}
		if existing == nil {
			id := make([]byte, 8)
			rand.Read(id)
			in.ID = hex.EncodeToString(id)
		} else {
			in.Kind = existing.Kind // тип не меняется: от него зависят данные на диске
			if in.Kind != "" {
				in.Runtime = existing.Runtime // и версия СУБД тоже
			}
		}
		in.Password = "" // пароль меняется только через /password: его надо сменить и в самой СУБД
		if existing != nil {
			in.Password = existing.Password
		}
		if in.Kind != "" {
			if err := prepareDB(&in); err != nil {
				fail(w, http.StatusBadRequest, err)
				return
			}
		}
		if err := validate(&in, others); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		if existing == nil {
			in.Enabled = false
			sites = append(sites, &in)
		} else {
			in.ID, in.Enabled = existing.ID, existing.Enabled
			*existing = in
			if p := procs[existing.ID]; p != nil && p.cmd != nil { // перезапуск с новыми настройками
				done := p.done
				stopSite(existing.ID)
				go func() {
					<-done
					mu.Lock()
					if s := siteByID(in.ID); s != nil && s.Enabled {
						startSite(s)
					}
					mu.Unlock()
				}()
			}
		}
		saveSites()
		reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("DELETE /api/sites/{id}", withSite(func(s *Site) (any, error) {
		stopSite(s.ID)
		for i, o := range sites {
			if o == s {
				sites = append(sites[:i], sites[i+1:]...)
				break
			}
		}
		saveSites()
		return struct{}{}, nil
	}))
	projectAction := func(start bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var in struct{ Project string }
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
				fail(w, http.StatusBadRequest, errors.New("Некорректные данные"))
				return
			}
			mu.Lock()
			for _, s := range sites {
				if s.Project != in.Project {
					continue
				}
				if start {
					startSite(s)
				} else {
					stopSite(s.ID)
				}
				s.Enabled = start
			}
			saveSites()
			mu.Unlock()
			reply(w, http.StatusOK, struct{}{})
		}
	}
	// проект: создать, переименовать, перекрасить. Проекты хранятся вместе с цветами.
	mux.HandleFunc("POST /api/project", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Name, Rename, Color string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
			fail(w, http.StatusBadRequest, errors.New("Некорректные данные"))
			return
		}
		in.Name, in.Rename = strings.TrimSpace(in.Name), strings.TrimSpace(in.Rename)
		if in.Name == "" || len(in.Name) > 60 || len(in.Rename) > 60 {
			fail(w, http.StatusBadRequest, errors.New("Укажите название проекта, до 60 символов"))
			return
		}
		if in.Color != "" && !colorRe.MatchString(in.Color) {
			fail(w, http.StatusBadRequest, errors.New("Некорректный цвет"))
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if in.Rename != "" && in.Rename != in.Name {
			if colors[in.Rename] != "" {
				fail(w, http.StatusBadRequest, errors.New("Проект с таким названием уже есть"))
				return
			}
			colors[in.Rename] = colors[in.Name]
			delete(colors, in.Name)
			for _, s := range sites {
				if s.Project == in.Name {
					s.Project = in.Rename
				}
			}
			in.Name = in.Rename
			saveSites()
		}
		if in.Color != "" {
			colors[in.Name] = in.Color
		} else if colors[in.Name] == "" {
			colors[in.Name] = pickColor()
		}
		saveColors()
		reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/project-delete", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Name string }
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in)
		mu.Lock()
		defer mu.Unlock()
		for _, s := range sites {
			if s.Project == in.Name {
				fail(w, http.StatusBadRequest, errors.New("В проекте есть сайты или базы — сначала перенесите или удалите их"))
				return
			}
		}
		delete(colors, in.Name)
		saveColors()
		reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/install", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Formula string }
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in)
		mu.Lock()
		defer mu.Unlock()
		if !slices.Contains(formulae, in.Formula) { // только из списка Homebrew: имя уходит в команду
			fail(w, http.StatusBadRequest, errors.New("Такой среды нет в списке"))
			return
		}
		if brewBusy != "" {
			fail(w, http.StatusConflict, errors.New("Дождитесь конца установки "+brewBusy))
			return
		}
		brewBusy, brewLog = in.Formula, []string{"$ brew install " + in.Formula}
		go func() {
			cmd := exec.Command(brewBin, "install", in.Formula)
			cmd.Env = append(os.Environ(), "HOMEBREW_NO_ENV_HINTS=1", "HOMEBREW_NO_COLOR=1", "HOMEBREW_NO_INSTALL_CLEANUP=1")
			pr, pw, _ := os.Pipe()
			cmd.Stdout, cmd.Stderr = pw, pw
			err := cmd.Start()
			pw.Close()
			if err == nil {
				sc := bufio.NewScanner(pr)
				for sc.Scan() {
					mu.Lock()
					if brewLog = append(brewLog, sc.Text()); len(brewLog) > 200 {
						brewLog = brewLog[len(brewLog)-200:]
					}
					mu.Unlock()
				}
				err = cmd.Wait()
			}
			pr.Close()
			mu.Lock()
			if err != nil {
				brewLog = append(brewLog, "— установка не удалась: "+err.Error())
			} else {
				brewLog = append(brewLog, "— готово")
			}
			brewBusy = ""
			mu.Unlock()
		}()
		reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/start-all", projectAction(true))
	mux.HandleFunc("POST /api/stop-all", projectAction(false))
	// в окне приложения ссылки не открывают браузер — открываем сами
	mux.HandleFunc("POST /api/sites/{id}/open", withSite(func(s *Site) (any, error) {
		if s.Domain == "" {
			return nil, errors.New("У сайта нет домена")
		}
		u := "https://" + s.Domain
		if httpsPort != 443 {
			u += ":" + strconv.Itoa(httpsPort)
		}
		return struct{}{}, exec.Command("open", u).Start()
	}))
	mux.HandleFunc("POST /api/sites/{id}/password", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Password string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil {
			fail(w, http.StatusBadRequest, errors.New("Некорректные данные"))
			return
		}
		withSite(func(s *Site) (any, error) {
			p := procs[s.ID]
			if err := setDBPassword(s, in.Password, p != nil && p.cmd != nil); err != nil {
				return nil, err
			}
			saveSites()
			return struct{}{}, nil
		})(w, r)
	})
	mux.HandleFunc("GET /api/sites/{id}/env", withSite(func(s *Site) (any, error) { return readEnv(s.Dir) }))
	mux.HandleFunc("POST /api/sites/{id}/env-create", withSite(func(s *Site) (any, error) {
		if err := createEnv(s.Dir); err != nil {
			return nil, err
		}
		return readEnv(s.Dir)
	}))
	mux.HandleFunc("POST /api/sites/{id}/env", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Content string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
			fail(w, http.StatusBadRequest, errors.New("Файл .env слишком большой или запрос повреждён"))
			return
		}
		withSite(func(s *Site) (any, error) { return struct{}{}, writeEnv(s.Dir, in.Content) })(w, r)
	})
	mux.HandleFunc("POST /api/sites/{id}/start", setEnabled(true))
	mux.HandleFunc("POST /api/sites/{id}/stop", setEnabled(false))
	mux.HandleFunc("GET /api/sites/{id}/log", withSite(func(s *Site) (any, error) {
		lines := []string{}
		if p := procs[s.ID]; p != nil {
			lines = append(lines, p.log...)
		}
		return map[string]any{"log": lines}, nil
	}))
	mux.HandleFunc("POST /api/sites/{id}/hosts", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		s := siteByID(r.PathValue("id"))
		domain := ""
		if s != nil {
			domain = s.Domain
		}
		mu.Unlock()
		if !domainRe.MatchString(domain) { // в root-шелл попадают только [a-z0-9.-]
			fail(w, http.StatusBadRequest, errors.New("У сайта нет домена"))
			return
		}
		// macOS покажет системный запрос пароля администратора
		if _, err := run("osascript", "-e", `do shell script "echo '127.0.0.1 `+domain+`' >> /etc/hosts" with administrator privileges`); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/check-update", func(w http.ResponseWriter, _ *http.Request) {
		if err := checkUpdate(); err != nil {
			fail(w, http.StatusBadGateway, err)
			return
		}
		reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/update", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		url, busy := latestAt, updating
		updating = url != "" && !busy
		mu.Unlock()
		if url == "" || busy {
			fail(w, http.StatusConflict, errors.New("Обновления нет или оно уже ставится"))
			return
		}
		err := installUpdate(url, stopAll)
		if err != nil {
			mu.Lock()
			updating = false
			mu.Unlock()
			fail(w, http.StatusBadGateway, err)
			return
		}
		reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/trust", func(w http.ResponseWriter, _ *http.Request) {
		home, _ := os.UserHomeDir()
		// доверие только для текущего пользователя; macOS сам спросит пароль
		if _, err := run("security", "add-trusted-cert", "-r", "trustRoot", "-k", filepath.Join(home, "Library/Keychains/login.keychain-db"), filepath.Join(dataDir, "ca.crt")); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/pick-folder", func(w http.ResponseWriter, _ *http.Request) {
		dir, err := run("osascript", "-e", "POSIX path of (choose folder)")
		if err != nil {
			fail(w, http.StatusBadRequest, errors.New("Папка не выбрана"))
			return
		}
		reply(w, http.StatusOK, map[string]string{"dir": strings.TrimSuffix(dir, "/")})
	})

	// API запускает команды: не пускаем чужие сайты (CSRF) и подменённый Host (DNS rebinding)
	allowed := map[string]bool{"127.0.0.1:" + strconv.Itoa(uiPort): true, "localhost:" + strconv.Itoa(uiPort): true}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if !allowed[r.Host] || (origin != "" && !allowed[strings.TrimPrefix(origin, "http://")]) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func main() {
	dataDir = os.Getenv("LOKAL_DATA")
	if dataDir == "" {
		home, _ := os.UserHomeDir()
		dataDir = filepath.Join(home, ".lokal")
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		log.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dataDir, "sites.json")); err == nil {
		if err := json.Unmarshal(b, &sites); err != nil {
			log.Fatal("sites.json повреждён: ", err)
		}
	}
	if b, err := os.ReadFile(filepath.Join(dataDir, "colors.json")); err == nil {
		json.Unmarshal(b, &colors) // повреждён — цвета просто выберутся заново
	}
	findBrew()
	go loadFormulae()
	if err := loadCA(); err != nil {
		log.Fatal(err)
	}
	startProxy()

	mu.Lock()
	for _, s := range sites {
		if s.Enabled {
			startSite(s)
		}
	}
	mu.Unlock()

	go func() { // сборка без версии обновления не ищет
		for version != "dev" {
			checkUpdate()
			time.Sleep(6 * time.Hour)
		}
	}()
	stopAll = func() {
		mu.Lock()
		for id := range procs {
			stopSite(id)
		}
		os.Exit(0)
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() { <-sig; stopAll() }()

	addr := "127.0.0.1:" + strconv.Itoa(uiPort)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		// скорее всего, WLH уже запущен; из Finder вывода не видно, поэтому говорим окном
		if os.Getenv("LOKAL_HEADLESS") == "" {
			exec.Command("osascript", "-e", `display alert "WLH уже запущен" message "Порт панели `+strconv.Itoa(uiPort)+` занят: другая копия WLH уже работает. Закройте её и откройте программу снова."`).Run()
		}
		log.Fatal("панель управления: ", err)
	}
	go func() { log.Fatal(http.Serve(ln, routes())) }()

	if os.Getenv("LOKAL_HEADLESS") != "" { // без окна: панель по адресу http://addr
		log.Println("WLH: http://" + addr)
		select {}
	}
	w := webview.New(false)
	w.SetTitle("WLH")
	setupWindow(w.Window())
	w.SetSize(1280, 800, webview.HintNone)
	w.SetSize(1100, 720, webview.HintMin) // меньше панели не помещаются
	w.Navigate("http://" + addr)
	w.Run() // до закрытия окна
	stopAll()
}

// окно macOS должно жить в главном потоке ОС
func init() { runtime.LockOSThread() }
