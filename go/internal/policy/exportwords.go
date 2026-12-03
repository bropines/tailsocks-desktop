package policy

// The words of the text for an AI agent. They are those of Android's
// strings_admin_policy_export.xml (c2224f4b), apart from the last six.
type exportWords struct {
	title, titleHeadscale, task, taskHeadscale, taskEnd string

	linkSyntax, linkACLs, linkGrants, linkTags, linkTests, linkAutogroups string
	linkRemote, linkHeadscalePolicy, linkHeadscaleFeatures                string

	tailnet, name, dns, tailscale, headscale, inDatabase, inFile string
	noRoles, external, made                                      string

	users, userColumns, groups, devices, deviceColumns, policy string

	none, notLoaded, unknown, unparsed, sharedIn, notAuthorized string
	online, lastSeen, offline, approved, notApproved            string
	advertised, noExpiry                                        string

	leftOut, replaced, hidden, noComments, notEverything, unparsedHidden string
}

var exportEnglish = exportWords{
	title:          "Map of my Tailscale network",
	titleHeadscale: "Map of my Headscale network",
	task:           "Here is a map of my Tailscale network. Before anything else, read Tailscale's current documentation — it changes, and the policy may use features newer than what you know:",
	taskHeadscale:  "Here is a map of my network on Headscale, a self-hosted control server for Tailscale clients. Before anything else, read Headscale's current documentation — it supports only part of Tailscale's policy — and Tailscale's for the syntax it follows:",
	taskEnd:        "Then ask me what I need. Do not change anything until I say so. When you propose a change to the policy, give the whole edited section of the policy file (for example the whole \"grants\" list) and a test for it (an entry of \"tests\").",

	linkSyntax:            "Policy file syntax",
	linkACLs:              "ACLs",
	linkGrants:            "Grants",
	linkTags:              "Tags",
	linkTests:             "Tests",
	linkAutogroups:        "Autogroups",
	linkRemote:            "TailSocks remote management (TCP port 28115)",
	linkHeadscalePolicy:   "Headscale: policy",
	linkHeadscaleFeatures: "Headscale: what it supports",

	tailnet:    "Tailnet",
	name:       "Name: %s",
	dns:        "MagicDNS domain: %s",
	tailscale:  "Control server: Tailscale",
	headscale:  "Control server: Headscale %s",
	inDatabase: "The policy is kept in Headscale's database and set through its API.",
	inFile:     "The policy is a file on the Headscale server: changes are made in that file.",
	noRoles:    "Headscale has no user roles; tagged devices belong to no user.",
	external:   "The policy is managed outside the admin console (for example from a Git repository): changes are made there.",
	made:       "Map made: %s",

	users:         "Users (%d)",
	userColumns:   "Login|Name|Role",
	groups:        "Groups, as the policy defines them",
	devices:       "Devices (%d)",
	deviceColumns: "Device|Owner or tags|OS|Client|Tailscale IPv4|Tailscale IPv6|Online|Exit node|Subnet routes|Key expiry",
	policy:        "Policy file",

	none:          "none",
	notLoaded:     "not loaded",
	unknown:       "unknown",
	unparsed:      "The policy file does not parse.",
	sharedIn:      "shared in from another tailnet",
	notAuthorized: "not authorized",
	online:        "online",
	lastSeen:      "last seen %s",
	offline:       "offline",
	approved:      "approved",
	notApproved:   "not approved",
	advertised:    "advertised, %s",
	noExpiry:      "never (expiry disabled)",

	leftOut:        "Left out of this map: %s.",
	replaced:       "Replaced with made-up values, the same one each time: %s. Do not put them into a policy. Ask me for the real ones.",
	hidden:         "Hidden: %s.",
	noComments:     "comments in the policy file",
	notEverything:  "Logins and names|addresses",
	unparsedHidden: "The policy file is not here: it does not parse, so what is hidden could not be found in it.",
}

var exportRussian = exportWords{
	title:          "Карта моей сети Tailscale",
	titleHeadscale: "Карта моей сети на Headscale",
	task:           "Ниже — карта моей сети Tailscale. Сначала прочитай актуальную документацию Tailscale — она меняется, и в политике могут быть возможности новее тех, что ты знаешь:",
	taskHeadscale:  "Ниже — карта моей сети на Headscale (это свой сервер управления для клиентов Tailscale). Сначала прочитай актуальную документацию Headscale — он поддерживает только часть политики Tailscale — и документацию Tailscale по синтаксису, которому он следует:",
	taskEnd:        "Потом спроси, что мне нужно. Ничего не меняй, пока я не скажу. Если предлагаешь изменить политику, приводи изменённый раздел файла целиком (например, весь список \"grants\") и тест к нему (запись в \"tests\").",

	linkSyntax:            "Синтаксис файла политики",
	linkACLs:              "ACL",
	linkGrants:            "Гранты",
	linkTags:              "Теги",
	linkTests:             "Тесты",
	linkAutogroups:        "Автогруппы",
	linkRemote:            "Удалённое управление TailSocks (TCP-порт 28115)",
	linkHeadscalePolicy:   "Headscale: политика",
	linkHeadscaleFeatures: "Headscale: что он поддерживает",

	tailnet:    "Tailnet",
	name:       "Название: %s",
	dns:        "Домен MagicDNS: %s",
	tailscale:  "Сервер управления: Tailscale",
	headscale:  "Сервер управления: Headscale %s",
	inDatabase: "Политика хранится в базе Headscale и задаётся через его API.",
	inFile:     "Политика — файл на сервере Headscale: менять её нужно в этом файле.",
	noRoles:    "В Headscale нет ролей пользователей; устройства с тегами не принадлежат никому.",
	external:   "Политика ведётся вне консоли администратора (например, в Git-репозитории): менять её нужно там.",
	made:       "Карта составлена: %s",

	users:         "Пользователи (%d)",
	userColumns:   "Логин|Имя|Роль",
	groups:        "Группы, как их задаёт политика",
	devices:       "Устройства (%d)",
	deviceColumns: "Устройство|Владелец или теги|ОС|Клиент|IPv4 в Tailscale|IPv6 в Tailscale|В сети|Выходной узел|Маршруты подсетей|Срок ключа",
	policy:        "Файл политики",

	none:          "нет",
	notLoaded:     "не загружено",
	unknown:       "неизвестно",
	unparsed:      "Файл политики не разбирается.",
	sharedIn:      "из другого tailnet",
	notAuthorized: "не авторизовано",
	online:        "в сети",
	lastSeen:      "был в сети %s",
	offline:       "не в сети",
	approved:      "одобрен",
	notApproved:   "не одобрен",
	advertised:    "предложен, %s",
	noExpiry:      "бессрочно (срок отключён)",

	leftOut:        "В этой карте нет: %s.",
	replaced:       "Заменено вымышленными значениями, каждый раз одними и теми же: %s. Не вставляй их в политику, а спроси у меня настоящие.",
	hidden:         "Скрыто: %s.",
	noComments:     "комментарии в файле политики",
	notEverything:  "логины и имена|адреса",
	unparsedHidden: "Файла политики здесь нет: он не разбирается, поэтому найти в нём то, что нужно скрыть, нельзя.",
}
