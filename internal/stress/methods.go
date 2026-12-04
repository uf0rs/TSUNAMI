package stress

import (
	"context"
	"strconv"
	"time"

	"stressforge/internal/i18n"
)

// Method — описание метода стресс-теста (RU + EN).
type Method struct {
	ID      string // технический id для протокола
	Name    string // название (RU)
	NameEN  string // название (EN)
	Cat     string // WEB | NET | MC
	Power   int    // 1..5 — «сила» (звёздочки)
	Desc    string // описание (RU)
	DescEN  string // описание (EN)
	How     string // подробности (RU): что делает / как работает / что проверяет
	HowEN   string // подробности (EN)
	Threads int    // потоков по умолчанию
	RPS     int    // RPS по умолчанию (0 = без лимита, -1 = не применимо)
	Seconds int    // длительность по умолчанию
	Run     func(ctx context.Context, t Target, p Params, s *Stats)
}

// NameL / DescL / HowL — локализованные поля.
func (m *Method) NameL() string { return i18n.T(m.Name, m.NameEN) }
func (m *Method) DescL() string { return i18n.T(m.Desc, m.DescEN) }
func (m *Method) HowL() string  { return i18n.T(m.How, m.HowEN) }

// Methods — ВСЕ методы стресс-теста, от самых слабых к самым сильным.
// Дефолты — максимальная нагрузка с одного ПК (до1000 потоков).
var Methods = []*Method{
	// ============ WEB (HTTP/HTTPS) ============
	{
		ID: "http-ping", Name: "HTTP Ping", NameEN: "HTTP Ping", Cat: "WEB", Power: 1,
		Desc:   "Один запрос к странице, замер времени ответа. Самый слабый уровень — диагностика.",
		DescEN: "Single page request with response-time measurement. Weakest level — diagnostics.",
		How: "ЧТО ДЕЛАЕТ: отправляет ровно один GET-запрос к странице и замеряет время от запроса до полного ответа.\n" +
			"КАК РАБОТАЕТ: клиент открывает соединение, шлёт GET, читает ответ и показывает код (200/404/500) и задержку в миллисекундах. Ничего не «атакует» — это чистый пинг.\n" +
			"ЧТО ПРОВЕРЯЕТ: отвечает ли сайт вообще, какой у него код и базовая задержка. Это отправная точка перед любым тестом.",
		HowEN: "WHAT IT DOES: sends exactly one GET request to the page and measures the time until the full response.\n" +
			"HOW IT WORKS: the client opens a connection, sends GET, reads the response and shows the status code (200/404/500) and latency in milliseconds. It does not “attack” anything — it is a plain ping.\n" +
			"WHAT IT CHECKS: whether the site responds at all, its status code and base latency. This is the starting point before any test.",
		Threads: 1, RPS: -1, Seconds: 10,
		Run: HttpPing,
	},
	{
		ID: "http-get-lite", Name: "GET Лёгкий", NameEN: "GET Lite", Cat: "WEB", Power: 1,
		Desc:   "Мягкий поток GET-запросов: 10 запросов в секунду. Тест устойчивости к лёгкой нагрузке.",
		DescEN: "Gentle GET stream: 10 requests per second. Stability check under light load.",
		How: "ЧТО ДЕЛАЕТ: поток GET-запросов со скоростью 10 запросов в секунду.\n" +
			"КАК РАБОТАЕТ: токен-бакет выдаёт по10 «разрешений» в секунду; свободные потоки берут токен и шлют обычный GET со случайным User-Agent.\n" +
			"ЧТО ПРОВЕРЯЕТ: базовую отзывчивость под нагрузкой уровня «десятки активных посетителей». Если здесь растут ошибки — сервер не готов и к большему.",
		HowEN: "WHAT IT DOES: a stream of GET requests at a rate of 10 requests per second.\n" +
			"HOW IT WORKS: a token bucket issues10 “permits” per second; idle workers take a token and send a normal GET with a random User-Agent.\n" +
			"WHAT IT CHECKS: baseline responsiveness at the load of “dozens of active visitors”. If errors grow here, the server is not ready for more.",
		Threads: 8, RPS: 10, Seconds: 30,
		Run: HttpGet,
	},
	{
		ID: "http-get-med", Name: "GET Средний", NameEN: "GET Medium", Cat: "WEB", Power: 2,
		Desc:   "Средний поток GET-запросов: 100 RPS. Нагрузка уровня «сотня активных посетителей».",
		DescEN: "Medium GET stream: 100 RPS. Load of “a hundred active visitors”.",
		How: "ЧТО ДЕЛАЕТ: 100 GET-запросов в секунду — как100 одновременных активных посетителей.\n" +
			"КАК РАБОТАЕТ: 64 потока делят лимит100 RPS; соединения переиспользуются (keep-alive), как в реальном браузере.\n" +
			"ЧТО ПРОВЕРЯЕТ: работу кэша, пула соединений с базой данных и стабильность кода обработки запросов.",
		HowEN: "WHAT IT DOES: 100 GET requests per second — like100 simultaneous active visitors.\n" +
			"HOW IT WORKS:64 workers share the100 RPS limit; connections are reused (keep-alive), like in a real browser.\n" +
			"WHAT IT CHECKS: caching, the database connection pool and the stability of the request-handling code.",
		Threads: 64, RPS: 100, Seconds: 30,
		Run: HttpGet,
	},
	{
		ID: "http-get-hard", Name: "GET Сильный", NameEN: "GET Hard", Cat: "WEB", Power: 3,
		Desc:   "Сильный поток GET-запросов: 1000 RPS. Проверка под нагрузкой «прайм-тайм».",
		DescEN: "Heavy GET stream: 1000 RPS. Prime-time load test.",
		How: "ЧТО ДЕЛАЕТ: 1000 GET-запросов в секунду — уровень «прайм-тайм» большого сайта.\n" +
			"КАК РАБОТАЕТ: 128 потоков разделяют лимит1000 RPS; каждый запрос со случайным User-Agent и keep-alive.\n" +
			"ЧТО ПРОВЕРЯЕТ: узкие места — размер пула соединений, CPU на обработку запросов, скорость отдачи статики.",
		HowEN: "WHAT IT DOES: 1000 GET requests per second — the “prime time” level of a large site.\n" +
			"HOW IT WORKS:128 workers share the1000 RPS limit; every request carries a random User-Agent and keep-alive.\n" +
			"WHAT IT CHECKS: bottlenecks — connection pool size, CPU spent on request handling, static delivery speed.",
		Threads: 128, RPS: 1000, Seconds: 30,
		Run: HttpGet,
	},
	{
		ID: "http-get-max", Name: "GET Максимум", NameEN: "GET Maximum", Cat: "WEB", Power: 4,
		Desc:   "GET без ограничений: 512 потоков, без keep-alive — новое соединение на каждый запрос.",
		DescEN: "Unlimited GET: 512 workers, no keep-alive — a fresh connection per request.",
		How: "ЧТО ДЕЛАЕТ: GET-запросы без всякого ограничения скорости и без keep-alive: каждая нить крутит запросы непрерывно, на каждый — свежее соединение.\n" +
			"КАК РАБОТАЕТ: лимит RPS отключён; соединение открывается и закрывается на каждом запросе — сервер принимает и рвёт сотни соединений в секунду.\n" +
			"ЧТО ПРОВЕРЯЕТ: абсолютный потолок сервера: при каком темпе начнутся5xx, таймауты и обрывы.",
		HowEN: "WHAT IT DOES: GET requests with no speed limit and no keep-alive: every worker loops continuously, a fresh connection per request.\n" +
			"HOW IT WORKS: the RPS cap is off; a connection is opened and closed for every request — the server accepts and tears down hundreds of connections per second.\n" +
			"WHAT IT CHECKS: the absolute ceiling of the server: at what rate 5xx, timeouts and resets begin.",
		Threads: 512, RPS: 0, Seconds: 30,
		Run: HttpGet,
	},
	{
		ID: "http-post-max", Name: "POST Максимум", NameEN: "POST Maximum", Cat: "WEB", Power: 4,
		Desc:   "POST без ограничений: тело разбирается на каждом запросе, соединение свежее.",
		DescEN: "Unlimited POST: the body is parsed on every request, fresh connection each time.",
		How: "ЧТО ДЕЛАЕТ: POST-запросы с телом (256 байт) без ограничения скорости и без keep-alive.\n" +
			"КАК РАБОТАЕТ: как GET Максимум, но сервер к тому же обязан прочитать и разобрать тело каждого запроса (парсинг, валидация, возможно запись).\n" +
			"ЧТО ПРОВЕРЯЕТ: обработчики форм и API — обработка POST почти всегда тяжелее чтения статики.",
		HowEN: "WHAT IT DOES: POST requests with a body (256 bytes), no speed limit and no keep-alive.\n" +
			"HOW IT WORKS: like GET Maximum, but the server must also read and parse the body of every request (parsing, validation, possibly a write).\n" +
			"WHAT IT CHECKS: form and API handlers — POST processing is almost always heavier than serving static files.",
		Threads: 512, RPS: 0, Seconds: 30,
		Run: HttpPost,
	},
	{
		ID: "http-multi-path", Name: "Multi-Path (обход кэша)", NameEN: "Multi-Path (cache bypass)", Cat: "WEB", Power: 4,
		Desc:   "Случайные пути и заголовки (X-Forwarded-For, cache-buster): обход кэша и CDN-правил.",
		DescEN: "Random paths and headers (X-Forwarded-For, cache-buster): bypasses cache and CDN rules.",
		How: "ЧТО ДЕЛАЕТ: каждый запрос уходит на случайный путь (/api/users, /search?q=..., /wp-login.php…) с уникальной меткой в query и случайными заголовками.\n" +
			"КАК РАБОТАЕТ: вместо повторяющегося GET одного URL — рандомизация пути, query и X-Forwarded-For, поэтому кэш не узнаёт запрос и отдаёт «диск».\n" +
			"ЧТО ПРОВЕРЯЕТ: настоящую мощность бэкенда — сработает ли кэш/CDN или каждый запрос уйдёт в приложение и базу.",
		HowEN: "WHAT IT DOES: every request goes to a random path (/api/users, /search?q=..., /wp-login.php…) with a unique query tag and random headers.\n" +
			"HOW IT WORKS: instead of repeating one URL, the path, query and X-Forwarded-For are randomized, so the cache cannot recognize the request and must hit the origin.\n" +
			"WHAT IT CHECKS: the real power of the backend — whether cache/CDN works or every request reaches the app and the database.",
		Threads: 256, RPS: 0, Seconds: 30,
		Run: HttpMultiPath,
	},
	{
		ID: "http-header", Name: "Header Flood", NameEN: "Header Flood", Cat: "WEB", Power: 4,
		Desc:   "Запросы со 120 заголовками каждый — разбор заголовков на стороне сервера.",
		DescEN: "Requests with 120 headers each — header parsing load on the server.",
		How: "ЧТО ДЕЛАЕТ: каждый запрос несёт120 дополнительных заголовков (X-Sf-000…X-Sf-119) со случайными значениями.\n" +
			"КАК РАБОТАЕТ: сервер тратит время и память на разбор и хранение заголовков каждого запроса; запросы шлются без keep-alive — новое соединение на каждый раз.\n" +
			"ЧТО ПРОВЕРЯЕТ: лимиты на заголовки (например, nginx large_client_header_buffers) — при переполнении сервер отвечает431 или рвёт соединение.",
		HowEN: "WHAT IT DOES: every request carries120 extra headers (X-Sf-000…X-Sf-119) with random values.\n" +
			"HOW IT WORKS: the server spends time and memory parsing and storing the headers of every request; requests are sent without keep-alive — a new connection each time.\n" +
			"WHAT IT CHECKS: header limits (e.g. nginx large_client_header_buffers) — on overflow the server replies431 or drops the connection.",
		Threads: 256, RPS: 0, Seconds: 30,
		Run: HttpHeader,
	},
	{
		ID: "tls-handshake", Name: "TLS Handshake Flood", NameEN: "TLS Handshake Flood", Cat: "WEB", Power: 5,
		Desc:   "Массовое установление TLS-сессий — нагрузка на CPU и память TLS-стека сервера.",
		DescEN: "Mass TLS session setup — CPU and memory load on the server's TLS stack.",
		How: "ЧТО ДЕЛАЕТ: устанавливает TLS-соединение (рукопожатие) и тут же закрывает — HTTP-запрос даже не отправляется.\n" +
			"КАК РАБОТАЕТ: каждое рукопожатие = обмен ключами (RSA/ECDHE) на сервере. Клиент завершает сессию сразу после готовности канала, сервер уже потратил CPU. 512 потоков крутят это непрерывно.\n" +
			"ЧТО ПРОВЕРЯЕТ: CPU-мощность TLS-стека (nginx/Cloudflare-уровень). Требует HTTPS-цели — обычный HTTP не поймёт рукопожатие.",
		HowEN: "WHAT IT DOES: establishes a TLS connection (handshake) and closes it immediately — no HTTP request is even sent.\n" +
			"HOW IT WORKS: every handshake means a key exchange (RSA/ECDHE) on the server. The client finishes as soon as the channel is ready, but the CPU is already spent. 512 workers loop this continuously.\n" +
			"WHAT IT CHECKS: CPU power of the TLS stack (nginx/Cloudflare grade). Requires an HTTPS target — plain HTTP has no handshake.",
		Threads: 512, RPS: 0, Seconds: 30,
		Run: TlsHandshake,
	},
	{
		ID: "slowloris", Name: "Slowloris", NameEN: "Slowloris", Cat: "WEB", Power: 5,
		Desc:   "Соединения держатся открытыми, заголовки докачиваются по частям — исчерпание слотов.",
		DescEN: "Connections held open, headers fed in parts — slot exhaustion.",
		How: "ЧТО ДЕЛАЕТ: держит сотни соединений открытыми почти вечно и медленно докачивает в них заголовки.\n" +
			"КАК РАБОТАЕТ: отправляется начало запроса (GET / HTTP/1.1 + Host), а дальше каждые~10 секунд добавляется по одному безобидному заголовку. Сервер ждёт конца запроса и не закрывает сокет. Поток = одно занятое соединение (по умолчанию1000).\n" +
			"ЧТО ПРОВЕРЯЕТ: лимит одновременных соединений (worker_connections, threads, listen backlog). Если слоты кончились — обычные посетители не подключаются.",
		HowEN: "WHAT IT DOES: keeps hundreds of connections open almost forever and slowly feeds headers into them.\n" +
			"HOW IT WORKS: the start of a request is sent (GET / HTTP/1.1 + Host), then one harmless header is added every ~10 seconds. The server waits for the end of the request and never closes the socket. One worker = one occupied connection (1000 by default).\n" +
			"WHAT IT CHECKS: the simultaneous connection limit (worker_connections, threads, listen backlog). When slots run out, regular visitors cannot connect.",
		Threads: 1000, RPS: -1, Seconds: 30,
		Run: Slowloris,
	},
	{
		ID: "slow-body", Name: "Slow Body (медленное тело)", NameEN: "Slow Body", Cat: "WEB", Power: 5,
		Desc:   "POST с огромным Content-Length, тело докачивается по байтам — соединения висят минутами.",
		DescEN: "POST with a huge Content-Length, body fed byte by byte — connections hang for minutes.",
		How: "ЧТО ДЕЛАЕТ: POST-запрос с Content-Length:100000000, но тело докачивается по одному байту каждые400мс.\n" +
			"КАК РАБОТАЕТ: заголовки полные — сервер принимает запрос и начинает ждать тело. Ожидаемые100МБ при такой скорости не придут никогда, соединение висит до таймаута. 600 потоков =600 висящих загрузок.\n" +
			"ЧТО ПРОВЕРЯЕТ: таймауты чтения тела (client_body_timeout) и память на буферы незавершённых загрузок.",
		HowEN: "WHAT IT DOES: a POST with Content-Length:100000000 whose body is fed one byte every400ms.\n" +
			"HOW IT WORKS: headers are complete — the server accepts the request and starts waiting for the body. The expected100MB never arrives at that speed, so the connection hangs until timeout. 600 workers =600 hanging uploads.\n" +
			"WHAT IT CHECKS: body read timeouts (client_body_timeout) and memory used by buffers of unfinished uploads.",
		Threads: 600, RPS: -1, Seconds: 30,
		Run: SlowBody,
	},
	{
		ID: "slow-read", Name: "Slow Read (медленное чтение)", NameEN: "Slow Read", Cat: "WEB", Power: 5,
		Desc:   "Запрос полный, ответ читается по64 байта — буферы сервера заняты, соединения не закрываются.",
		DescEN: "Full request, response read 64 bytes at a time — server buffers stay busy.",
		How: "ЧТО ДЕЛАЕТ: обычный GET-запрос, но ответ клиент читает по64 байта с паузой150мс.\n" +
			"КАК РАБОТАЕТ: сервер уже отправляет ответ и держит сокет открытым, пока клиент «не дочитал». Пока буфер не пуст — соединение занято, данные не освобождаются. 400 потоков держат400 недочитанных ответов.\n" +
			"ЧТО ПРОВЕРЯЕТ: таймауты отправки (send_timeout) и размеры буферов — при нехватке память растёт на каждый «недочитанный» ответ.",
		HowEN: "WHAT IT DOES: a normal GET request, but the client reads the response64 bytes at a time with a150ms pause.\n" +
			"HOW IT WORKS: the server already sent the response and keeps the socket open until the client “finishes reading”. While the buffer is not empty the connection stays busy. 400 workers hold 400 unread responses.\n" +
			"WHAT IT CHECKS: send timeouts (send_timeout) and buffer sizes — with low memory every “unread” response costs RAM.",
		Threads: 400, RPS: -1, Seconds: 30,
		Run: SlowRead,
	},
	{
		ID: "chunked", Name: "Chunked Stream", NameEN: "Chunked Stream", Cat: "WEB", Power: 5,
		Desc:   "Бесконечное chunked-тело POST — сервер ждёт конца потока, соединения не освобождаются.",
		DescEN: "Infinite chunked POST body — the server waits for the end of the stream forever.",
		How: "ЧТО ДЕЛАЕТ: POST с Transfer-Encoding: chunked и бесконечной серией кусков по64 байта каждые300мс.\n" +
			"КАК РАБОТАЕТ: у chunked-тела нет заранее известного размера — сервер обязан читать поток до терминатора0-длины, который никогда не придёт. 600 потоков =600 вечных потоков.\n" +
			"ЧТО ПРОВЕРЯЕТ: обработку потоковых тел и таймауты — соединения заняты, пока сервер не отвалится сам.",
		HowEN: "WHAT IT DOES: a POST with Transfer-Encoding: chunked and an endless series of64-byte chunks every300ms.\n" +
			"HOW IT WORKS: a chunked body has no known size in advance — the server must read the stream until a zero-length terminator that never arrives. 600 workers = 600 eternal streams.\n" +
			"WHAT IT CHECKS: streaming body handling and timeouts — connections stay busy until the server gives up.",
		Threads: 600, RPS: -1, Seconds: 30,
		Run: ChunkedStream,
	},

	// ============ TCP / UDP ============
	{
		ID: "tcp-connect", Name: "TCP Connect", NameEN: "TCP Connect", Cat: "NET", Power: 2,
		Desc:   "Массовое открытие TCP-соединений с удержанием2с — проверка очереди accept.",
		DescEN: "Mass TCP connect with a2s hold — accept-queue test.",
		How: "ЧТО ДЕЛАЕТ: открывает TCP-соединения к порту и держит их2 секунды, затем повторяет. 1000 потоков = до1000 одновременных соединений.\n" +
			"КАК РАБОТАЕТ: «полное рукопожатие» (SYN-SYN-ACK-ACK) без данных; каждое соединение занимает запись в таблице соединений сервера на время удержания.\n" +
			"ЧТО ПРОВЕРЯЕТ: очередь accept и лимит одновременных соединений (maxconn, somaxconn). Не работает как SYN-flood — соединения честно завершаются.",
		HowEN: "WHAT IT DOES: opens TCP connections to the port, holds them for2 seconds, then repeats. 1000 workers = up to1000 simultaneous connections.\n" +
			"HOW IT WORKS: a full handshake (SYN-SYN-ACK-ACK) with no data; each connection occupies an entry in the server's connection table while held.\n" +
			"WHAT IT CHECKS: the accept queue and the simultaneous connection limit (maxconn, somaxconn). Not a SYN-flood — connections are closed cleanly.",
		Threads: 1000, RPS: 0, Seconds: 30,
		Run: TcpConnect,
	},
	{
		ID: "tcp-data", Name: "TCP Data Flood", NameEN: "TCP Data Flood", Cat: "NET", Power: 4,
		Desc:   "Соединение + поток данных16 КБ — нагрузка на чтение из сокетов.",
		DescEN: "Connection + a16 KB data stream — socket read load.",
		How: "ЧТО ДЕЛАЕТ: открывает соединение и пишет в него случайные16 КБ непрерывно, пока сервер не разорвёт связь. 512 потоков.\n" +
			"КАК РАБОТАЕТ: сервер принимает поток бессмысленных байт и тратит ресурсы на их приём; при закрытии клиент переподключается и продолжает.\n" +
			"ЧТО ПРОВЕРЯЕТ: стойкость протокольного обработчика к мусорному трафику (в отличие от HTTP — здесь нет структуры запроса).",
		HowEN: "WHAT IT DOES: opens a connection and continuously writes random16 KB into it until the server drops it. 512 workers.\n" +
			"HOW IT WORKS: the server accepts a stream of meaningless bytes and spends resources reading them; when closed, the client reconnects and continues.\n" +
			"WHAT IT CHECKS: robustness of the protocol handler against garbage traffic (unlike HTTP there is no request structure here).",
		Threads: 512, RPS: 0, Seconds: 30,
		Run: TcpPayload,
	},
	{
		ID: "udp-flood", Name: "UDP Flood", NameEN: "UDP Flood", Cat: "NET", Power: 4,
		Desc:   "Поток UDP-датаграмм4 КБ — нагрузка на сеть, файрвол и обработку дейтаграмм.",
		DescEN: "Stream of4 KB UDP datagrams — network, firewall and datagram processing load.",
		How: "ЧТО ДЕЛАЕТ: поток UDP-пакетов размером4 КБ на указанный порт. 500 потоков — 500 параллельных источников.\n" +
			"КАК РАБОТАЕТ: UDP без соединения — каждая датаграмма приходит «вслепую», сервер обязан принять и обработать её (нет отказа в подключении, как у TCP).\n" +
			"ЧТО ПРОВЕРЯЕТ: сеть, файрвол и логи — UDP-серверы (DNS, игры, QUIC) чаще всего переполняются именно потоком дейтаграмм.",
		HowEN: "WHAT IT DOES: a stream of4 KB UDP packets to the given port. 500 workers — 500 parallel sources.\n" +
			"HOW IT WORKS: connectionless UDP — every datagram arrives “blind”, the server must accept and process it (no refusal like TCP).\n" +
			"WHAT IT CHECKS: network, firewall and logs — UDP servers (DNS, games, QUIC) usually overflow from a datagram stream first.",
		Threads: 500, RPS: 0, Seconds: 30,
		Run: UdpFlood,
	},

	// ============ MINECRAFT DoS/DDoS ============
	{
		ID: "mc-ping", Name: "Minecraft DoS/DDoS: Ping", NameEN: "Minecraft DoS/DDoS: Ping", Cat: "MC", Power: 1,
		Desc:   "Один запрос списка серверов: версия, онлайн, MOTD. Самый слабый уровень для Minecraft.",
		DescEN: "One server-list request: version, online count, MOTD. Weakest Minecraft level.",
		How: "ЧТО ДЕЛАЕТ: один Server List Ping — клиент получает версию сервера, онлайн игроков и MOTD.\n" +
			"КАК РАБОТАЕТ: handshake (состояние status) → запрос статуса → сервер собирает JSON со списком игроков и отдаёт его.\n" +
			"ЧТО ПРОВЕРЯЕТ: отвечает ли Minecraft-сервер, на какой версии протокола и сколько игроков онлайн. Диагностика перед тестом.",
		HowEN: "WHAT IT DOES: one Server List Ping — the client receives the server version, online player count and MOTD.\n" +
			"HOW IT WORKS: handshake (status state) → status request → the server assembles a JSON with the player list and returns it.\n" +
			"WHAT IT CHECKS: whether the Minecraft server responds, its protocol version and how many players are online. Diagnostics before a test.",
		Threads: 1, RPS: -1, Seconds: 10,
		Run: func(ctx context.Context, t Target, p Params, s *Stats) {
			st, err := McPing(t.Host, t.Port, 10*time.Second)
			if err != nil {
				s.RecordErr(err)
				s.SetNote(i18n.T("нет ответа", "no response"))
				return
			}
			s.Requests.Add(1)
			s.SetNote(st.VersionName + ", онлайн " + strconv.Itoa(st.PlayersOnline) + "/" + strconv.Itoa(st.PlayersMax))
		},
	},
	{
		ID: "mc-status", Name: "Minecraft DoS/DDoS: Status", NameEN: "Minecraft DoS/DDoS: Status", Cat: "MC", Power: 2,
		Desc:   "Частые запросы списка серверов — нагрузка на обработку query/статуса.",
		DescEN: "Frequent server-list requests — load on query/status handling.",
		How: "ЧТО ДЕЛАЕТ: постоянные запросы списка серверов (100 потоков, без лимита).\n" +
			"КАК РАБОТАЕТ: каждый запрос заставляет сервер собрать JSON-статус: прочитать список игроков, версию, описание. Это отдельный код, не игровой тик.\n" +
			"ЧТО ПРОВЕРЯЕТ: обработку server-list ping под нагрузкой — часто падает первым на слабых хостингах.",
		HowEN: "WHAT IT DOES: constant server-list requests (100 workers, unlimited).\n" +
			"HOW IT WORKS: every request forces the server to assemble a status JSON: read the player list, version and description. This is separate code, not the game tick.\n" +
			"WHAT IT CHECKS: server-list ping handling under load — usually the first thing to fail on weak hostings.",
		Threads: 100, RPS: 0, Seconds: 30,
		Run: McStatusSpam,
	},
	{
		ID: "mc-login", Name: "Minecraft DoS/DDoS: Login", NameEN: "Minecraft DoS/DDoS: Login", Cat: "MC", Power: 4,
		Desc:   "Массовые Login Start со случайными никами: нагрузка на авторизацию и слоты входа.",
		DescEN: "Mass Login Start with random nicknames: login subsystem and join-slot load.",
		How: "ЧТО ДЕЛАЕТ: массовые попытки входа: handshake → Login Start со случайным ником → сразу отключение. Скорость задаёте вы: «сколько попыток входа».\n" +
			"КАК РАБОТАЕТ: каждый коннект проходит путь авторизации сервера (проверка ника, создание записи игрока в оффлайн-режиме, выделение слота входа), после чего соединение рвётся — и цикл повторяется новым ником.\n" +
			"ЧТО ПРОВЕРЯЕТ: подсистему входа и базу игроков — на многих серверах именно она первая умирает под нагрузкой.",
		HowEN: "WHAT IT DOES: mass login attempts: handshake → Login Start with a random nickname → immediate disconnect. You control the rate: “how many login attempts”.\n" +
			"HOW IT WORKS: every connection walks the server's login path (nickname check, offline-mode player record creation, join slot allocation), then drops — and the loop repeats with a new nickname.\n" +
			"WHAT IT CHECKS: the login subsystem and the player database — on many servers it dies under load first.",
		Threads: 1000, RPS: 0, Seconds: 30,
		Run: McLogin,
	},
	{
		ID: "mc-join", Name: "Minecraft DoS/DDoS: Join (игроки)", NameEN: "Minecraft DoS/DDoS: Join (players)", Cat: "MC", Power: 5,
		Desc:   "Указанное число «игроков» входит на сервер и держит сессии — основной тест Minecraft.",
		DescEN: "A chosen number of “players” join the server and hold sessions — the main Minecraft test.",
		How: "ЧТО ДЕЛАЕТ: вы указываете КОЛИЧЕСТВО ИГРОКОВ — столько «аккаунтов» (случайные ники, оффлайн-режим) входит на сервер с этого ПК, становится полноценными игроками, держит сессии и отвечает на keepalive; отвалившийся заменяется новым ником. Можно выбрать любую версию протокола (1.8–1.21+).\n" +
			"КАК РАБОТАЕТ: handshake → Login Start → Login Success → (при версии1.20.2+ состояние configuration) → состояние play. Пока сессия жива, сервер держит игрока: тикает его позицию, грузит чанки, считает тики мира. Удержание настраивается (по умолчанию60с). Итого на сервере: количество × число ПК.\n" +
			"ЧТО ПРОВЕРЯЕТ: самое тяжёлое для Minecraft-сервера — реальных игроков. Падают TPS, растёт память на чанки, кончаются слоты. Требуется offline-mode сервер (как пиратские).",
		HowEN: "WHAT IT DOES: you set the NUMBER OF PLAYERS — that many “accounts” (random nicknames, offline mode) join the server from this PC, become real players, hold sessions and answer keepalives; a dropped one is replaced by a new nickname. Any protocol version can be selected (1.8–1.21+).\n" +
			"HOW IT WORKS: handshake → Login Start → Login Success → (configuration state on 1.20.2+) → play state. While the session is alive the server keeps the player: ticking position, loading chunks, counting world ticks. Hold time is configurable (60s by default). Total on the server: count × number of PCs.\n" +
			"WHAT IT CHECKS: the heaviest thing for a Minecraft server — real players. TPS drops, chunk memory grows, slots run out. Requires an offline-mode server (like pirate ones).",
		Threads: 1000, RPS: -1, Seconds: 60,
		Run: McJoin,
	},
}

// ByID находит метод по id.
func ByID(id string) *Method {
	for _, m := range Methods {
		if m.ID == id {
			return m
		}
	}
	return nil
}

// ByNum находит метод по номеру в списке (1..len).
func ByNum(n int) *Method {
	if n < 1 || n > len(Methods) {
		return nil
	}
	return Methods[n-1]
}

// Num номер метода в реестре (1..20).
func (m *Method) Num() int {
	for i, x := range Methods {
		if x == m {
			return i + 1
		}
	}
	return 0
}
