//! The system's proxy settings on each system. What to read and to change is
//! in plain functions, which the tests check on every system. The tests never
//! run them on the real settings.
//!
//! - macOS: `networksetup`, for each network service with a device. A VPN's
//!   service has none. Only an administrator's account may change them.
//! - Windows: the LAN settings of WinINET, like the system's own settings. The
//!   API writes them and tells the other programs. VPN and dial-up connections
//!   have their own settings, which stay as they are.
//! - Linux: in KDE Plasma 5 and 6 KDE's own settings, see [`kde`]. Otherwise
//!   GNOME's with `gsettings`: desktops like it and many programs use them.
//!
//! The exceptions, such as local addresses, stay as the user has them. PAC and
//! automatic detection would win over the proxy, so they are turned off, but
//! their addresses stay.
#![allow(dead_code)] // each system uses only its own part

use super::system_proxy::{Found, Group, Os, Proxy};

pub mod kde;

/// Runs a program with its arguments and returns what it prints. The error
/// must not have what it prints when it reads: that may be a password.
type Run = fn(&[&str]) -> Result<String, String>;

fn value<'a>(group: &'a Group, name: &str) -> &'a str {
    group.values.iter().find(|(n, _)| n == name).map_or("", |(_, value)| value)
}

/// The values of `new` that differ, in its order.
fn changed<'a>(now: &'a Group, new: &'a Group) -> impl DoubleEndedIterator<Item = (&'a str, &'a str)> {
    let differs = |(name, v): &&(String, String)| value(now, name) != v;
    new.values.iter().filter(differs).map(|(name, v)| (name.as_str(), v.as_str()))
}

fn with(old: &Group, new: &[(&str, &str)]) -> Group {
    let mut group = old.clone();
    for (name, value) in &mut group.values {
        if let Some((_, v)) = new.iter().find(|(n, _)| n == name) {
            *value = (*v).to_owned();
        }
    }
    group
}

fn pairs<const N: usize>(values: [(&str, String); N]) -> Vec<(String, String)> {
    values.into_iter().map(|(name, value)| (name.to_owned(), value)).collect()
}

/// The values are "on HOST PORT", "off HOST PORT", or only "off" for a proxy
/// without an address, and "on" or "off" for the others.
pub mod mac {
    use super::*;

    const TOOL: &str = "/usr/sbin/networksetup";
    const WEB: &str = "web proxy";
    const SECURE: &str = "secure web proxy";
    const SOCKS: &str = "socks firewall proxy";
    const PAC: &str = "automatic proxy configuration";
    const DISCOVERY: &str = "auto proxy discovery";

    pub struct Mac(pub(super) Run);

    /// The same proxy, turned off. Its address stays.
    fn off(value: &str) -> String {
        match value.split_once(' ') {
            Some((_, address)) => format!("off {address}"),
            None => "off".to_owned(),
        }
    }

    /// The names of the services with a device, and whether they are enabled.
    ///
    /// ```text
    /// (1) Wi-Fi
    /// (Hardware Port: Wi-Fi, Device: en0)
    ///
    /// (*) Ethernet
    /// (Hardware Port: Ethernet, Device: en1)
    /// ```
    fn services(text: &str) -> Vec<(String, bool)> {
        let mut lines = text.lines().peekable();
        let mut out = Vec::new();
        while let Some(line) = lines.next() {
            let Some((number, name)) = line.strip_prefix('(').and_then(|l| l.split_once(") ")) else { continue };
            let enabled = !number.is_empty() && number.chars().all(|c| c.is_ascii_digit());
            let Some(port) = lines.next_if(|l| l.starts_with("(Hardware Port: ")) else { continue };
            let device = port.rsplit_once("Device: ").map_or("", |(_, device)| device.trim_end_matches(')'));
            if (enabled || number == "*") && !device.trim().is_empty() {
                out.push((name.to_owned(), enabled));
            }
        }
        out
    }

    /// What follows `name` and a colon.
    fn field<'a>(text: &'a str, name: &str) -> Option<&'a str> {
        text.lines().find_map(|l| l.strip_prefix(name)?.strip_prefix(':')).map(str::trim)
    }

    /// The value, and whether the proxy has a password.
    fn proxy(text: &str) -> Option<(String, bool)> {
        let state = match field(text, "Enabled")? {
            "Yes" => "on",
            "No" => "off",
            _ => return None,
        };
        let (host, port) = (field(text, "Server")?, field(text, "Port")?.parse::<u16>().ok()?);
        let in_address = host.contains('@');
        let password = field(text, "Authenticated Proxy Enabled")? != "0" || in_address;
        let value = match host {
            "" | "(null)" if state == "off" => state.to_owned(),
            _ if host.is_empty() || host.contains(char::is_whitespace) => return None,
            _ if in_address =>
            // it is not kept anywhere
            {
                format!("{state} - 0")
            }
            _ => format!("{state} {host} {port}"),
        };
        Some((value, password))
    }

    /// The address is not kept, it may have a password.
    fn pac(text: &str) -> Option<&'static str> {
        match field(text, "Enabled")? {
            "Yes" => Some("on"),
            "No" => Some("off"),
            _ => None,
        }
    }

    fn discovery(text: &str) -> Option<&'static str> {
        match field(text, "Auto Proxy Discovery")? {
            "On" => Some("on"),
            "Off" => Some("off"),
            _ => None,
        }
    }

    fn read_service(run: Run, name: String, active: bool) -> Result<Found, String> {
        fn unexpected(what: &str) -> String {
            format!("{TOOL} {what}: the answer is not as expected")
        }
        let mut password = false;
        let mut read_proxy = |what: &str| {
            let (value, has) = proxy(&run(&[TOOL, what, &name])?).ok_or_else(|| unexpected(what))?;
            password |= has;
            Ok::<_, String>(value)
        };
        let (web, secure) = (read_proxy("-getwebproxy")?, read_proxy("-getsecurewebproxy")?);
        let socks = read_proxy("-getsocksfirewallproxy")?;
        let read = |what: &str, parse: fn(&str) -> Option<&'static str>| {
            let value = parse(&run(&[TOOL, what, &name])?).ok_or_else(|| unexpected(what))?;
            Ok::<_, String>(value.to_owned())
        };
        let pac = read("-getautoproxyurl", pac)?;
        let discovery = read("-getproxyautodiscovery", discovery)?;
        let values = pairs([(WEB, web), (SECURE, secure), (SOCKS, socks), (PAC, pac), (DISCOVERY, discovery)]);
        Ok(Found { group: Group { name, values }, active, password })
    }

    /// The commands, without the program. A command for the address also turns
    /// its proxy on, so the state always comes after it.
    fn commands(now: &Group, new: &Group) -> Vec<Vec<String>> {
        let mut out = Vec::new();
        for (name, value) in changed(now, new) {
            let mut add = |parts: &[&str]| out.push(parts.iter().map(|p| (*p).to_owned()).collect());
            let mut words = value.split(' ');
            let state = words.next().unwrap_or_default();
            match name {
                PAC => add(&["-setautoproxystate", &new.name, state]),
                DISCOVERY => add(&["-setproxyautodiscovery", &new.name, state]),
                _ => {
                    let (set, set_state) = match name {
                        WEB => ("-setwebproxy", "-setwebproxystate"),
                        SOCKS => ("-setsocksfirewallproxy", "-setsocksfirewallproxystate"),
                        _ => ("-setsecurewebproxy", "-setsecurewebproxystate"),
                    };
                    if let (Some(host), Some(port)) = (words.next(), words.next()) {
                        add(&[set, &new.name, host, port, "off"]); // "off": it has no password
                    }
                    add(&[set_state, &new.name, state]);
                }
            }
        }
        out
    }

    impl Os for Mac {
        fn read(&self) -> Result<Vec<Found>, String> {
            let list = (self.0)(&[TOOL, "-listnetworkserviceorder"])?;
            services(&list).into_iter().map(|(name, active)| read_service(self.0, name, active)).collect()
        }

        fn wanted(&self, old: &Group, proxy: Proxy) -> Group {
            let a = proxy.addr();
            let on = format!("on {} {}", a.ip(), a.port());
            // The kind that is not wanted is turned off, with its address kept,
            // so that nothing of the old settings wins over ours.
            let (web, secure, socks) = match proxy {
                Proxy::Http(_) => (on.clone(), on, off(value(old, SOCKS))),
                Proxy::Socks(_) => (off(value(old, WEB)), off(value(old, SECURE)), on),
            };
            with(old, &[(WEB, &web), (SECURE, &secure), (SOCKS, &socks), (PAC, "off"), (DISCOVERY, "off")])
        }

        fn write(&self, now: &Group, new: &Group) -> Result<(), String> {
            commands(now, new).iter().try_for_each(|command| {
                let mut args = vec![TOOL];
                args.extend(command.iter().map(String::as_str));
                let answer = (self.0)(&args)?;
                // It may say so and still end without an error.
                let wrong = ["Error", "not a recognized", "requires admin"].iter().any(|text| answer.contains(text));
                if wrong { Err(format!("{TOOL} {}: {}", command[0], answer.trim())) } else { Ok(()) }
            })
        }
    }

    #[cfg(test)]
    mod tests {
        use std::cell::RefCell;

        use super::*;

        const LIST: &str = "An asterisk (*) denotes that a network service is disabled.\n\
            (1) USB 10/100 (2) LAN\n(Hardware Port: USB 10/100, LAN, Device: en7)\n\n\
            (2) Wi-Fi\n(Hardware Port: Wi-Fi, Device: en0)\n\n\
            (*) Ethernet\n(Hardware Port: Ethernet, Device: en1)\n\n\
            (3) Example VPN\n(Hardware Port: com.example.vpn, Device: )\n\n";
        const OFF: &str = "Enabled: No\nServer: \nPort: 0\nAuthenticated Proxy Enabled: 0\n";
        const LAN: &str = "Enabled: Yes\nServer: 10.0.0.1\nPort: 8080\nAuthenticated Proxy Enabled: 0\n";

        thread_local! {
            static RAN: RefCell<Vec<Vec<String>>> = const { RefCell::new(Vec::new()) };
        }

        fn answer(args: &[&str]) -> Result<String, String> {
            RAN.with_borrow_mut(|ran| ran.push(args.iter().map(|a| (*a).to_owned()).collect()));
            assert_eq!(args[0], "/usr/sbin/networksetup");
            Ok(match args[1..] {
                ["-listnetworkserviceorder"] => LIST,
                ["-getwebproxy", "Wi-Fi"] => LAN,
                ["-getwebproxy" | "-getsecurewebproxy" | "-getsocksfirewallproxy", _] => OFF,
                ["-getautoproxyurl", "Wi-Fi"] => "URL: http://me:secret@10.0.0.1/wpad.dat\nEnabled: Yes\n",
                ["-getautoproxyurl", _] => "URL: (null)\nEnabled: No\n",
                ["-getproxyautodiscovery", _] => "Auto Proxy Discovery: Off\n",
                ["-setwebproxystate", ..] => "** Error: The parameters were not valid.\n",
                ["-setautoproxystate" | "-setwebproxy", ..] => "",
                _ => panic!("{args:?}"),
            }
            .into())
        }

        fn lines(now: &Group, new: &Group) -> Vec<String> {
            commands(now, new).iter().map(|c| c.join("|")).collect()
        }

        #[test]
        fn reads_the_services_with_a_device() {
            let found = Mac(answer).read().unwrap();
            let names: Vec<_> = found.iter().map(|f| (f.group.name.as_str(), f.active)).collect();
            assert_eq!(names, [("USB 10/100 (2) LAN", true), ("Wi-Fi", true), ("Ethernet", false)]);
            let values = |n: usize| found[n].group.values.iter().map(|(_, v)| v.as_str()).collect::<Vec<_>>();
            assert_eq!((values(0), values(1)), (vec!["off"; 5], vec!["on 10.0.0.1 8080", "off", "off", "on", "off"]));
            assert!(!format!("{found:?}").contains("secret"), "the address of PAC is not kept");
            assert!(found.iter().all(|f| !f.password));
        }

        #[test]
        fn a_password_is_noticed_and_an_unknown_answer_is_an_error() {
            let with_password = LAN.replace("Enabled: 0", "Enabled: 1");
            assert_eq!(proxy(&with_password), Some(("on 10.0.0.1 8080".into(), true)));
            let in_address = LAN.replace("10.0.0.1", "me:secret@10.0.0.1");
            assert_eq!(proxy(&in_address), Some(("on - 0".into(), true)));
            let off = LAN.replace("Enabled: Yes", "Enabled: No");
            assert_eq!(proxy(&off), Some(("off 10.0.0.1 8080".into(), false)));
            for bad in
                ["", "Enabled: Yes\n", "Enabled: Maybe\n", &LAN.replace("10.0.0.1", "a b"), &LAN.replace("8080", "x")]
            {
                assert_eq!(proxy(bad), None, "{bad}");
            }
            let error = read_service(|_| Ok("Server: secret".into()), "Wi-Fi".into(), true).unwrap_err();
            assert!(error.contains("-getwebproxy") && !error.contains("secret"), "{error}");
        }

        #[test]
        fn changes_and_puts_back_only_what_differs() {
            let found = Mac(answer).read().unwrap();
            let (lan, wifi) = (&found[0].group, &found[1].group);
            let proxy = Proxy::Http("127.0.0.1:1056".parse().unwrap());
            let new = Mac(answer).wanted(wifi, proxy);
            assert_eq!(
                lines(wifi, &new),
                [
                    "-setwebproxy|Wi-Fi|127.0.0.1|1056|off",
                    "-setwebproxystate|Wi-Fi|on",
                    "-setsecurewebproxy|Wi-Fi|127.0.0.1|1056|off",
                    "-setsecurewebproxystate|Wi-Fi|on",
                    "-setautoproxystate|Wi-Fi|off",
                ]
            );
            assert_eq!(
                lines(&new, wifi),
                [
                    "-setwebproxy|Wi-Fi|10.0.0.1|8080|off",
                    "-setwebproxystate|Wi-Fi|on",
                    "-setsecurewebproxystate|Wi-Fi|off",
                    "-setautoproxystate|Wi-Fi|on",
                ]
            );
            let new = Mac(answer).wanted(lan, proxy);
            assert_eq!(lines(lan, &new).len(), 4);
            assert!(lines(&new, &new).is_empty());
            // An address that was off comes back and stays off.
            let off = with(lan, &[(WEB, "off 10.0.0.1 8080")]);
            assert_eq!(
                lines(&new, &off)[..2],
                ["-setwebproxy|USB 10/100 (2) LAN|10.0.0.1|8080|off", "-setwebproxystate|USB 10/100 (2) LAN|off"]
            );

            // SOCKS5: the web proxies go off with their addresses kept, and the
            // SOCKS one is set. Back again it is as it was.
            let socks = Proxy::Socks("127.0.0.1:1055".parse().unwrap());
            let new = Mac(answer).wanted(wifi, socks);
            assert_eq!(
                lines(wifi, &new),
                [
                    "-setwebproxy|Wi-Fi|10.0.0.1|8080|off",
                    "-setwebproxystate|Wi-Fi|off",
                    "-setsocksfirewallproxy|Wi-Fi|127.0.0.1|1055|off",
                    "-setsocksfirewallproxystate|Wi-Fi|on",
                    "-setautoproxystate|Wi-Fi|off",
                ]
            );
            assert_eq!(
                lines(&new, wifi),
                [
                    "-setwebproxy|Wi-Fi|10.0.0.1|8080|off",
                    "-setwebproxystate|Wi-Fi|on",
                    "-setsocksfirewallproxystate|Wi-Fi|off",
                    "-setautoproxystate|Wi-Fi|on",
                ]
            );

            // The first error ends it.
            RAN.take();
            let error = Mac(answer).write(wifi, &Mac(answer).wanted(wifi, proxy)).unwrap_err();
            assert!(error.contains("-setwebproxystate: ** Error"), "{error}");
            assert_eq!(RAN.take().len(), 2);
        }
    }
}

/// The values are as `gsettings` prints them, and go back unchanged.
pub mod gnome {
    use super::*;

    const TOOL: &str = "gsettings";
    const SCHEMA: &str = "org.gnome.system.proxy";
    const MODE: &str = "org.gnome.system.proxy mode";
    /// The mode is the last one, so that it turns on what is complete.
    const KEYS: [&str; 7] = [
        "org.gnome.system.proxy.http host",
        "org.gnome.system.proxy.http port",
        "org.gnome.system.proxy.https host",
        "org.gnome.system.proxy.https port",
        "org.gnome.system.proxy.socks host",
        "org.gnome.system.proxy.socks port",
        MODE,
    ];

    pub struct Gnome(pub(super) Run);

    fn key(name: &str) -> (&str, &str) {
        name.split_once(' ').unwrap_or((SCHEMA, name))
    }

    impl Os for Gnome {
        fn read(&self) -> Result<Vec<Found>, String> {
            let get = |name: &str| {
                let (schema, key) = key(name);
                let value = (self.0)(&[TOOL, "get", schema, key])?.trim().to_owned();
                let bad = value.is_empty() || value.contains('\n');
                if bad { Err(format!("{TOOL} get {name}: the answer is not as expected")) } else { Ok(value) }
            };
            let mut password = get("org.gnome.system.proxy.http use-authentication")? != "false";
            let mut values = Vec::new();
            for name in KEYS {
                let mut value = get(name)?;
                if value.contains('@') {
                    (password, value) = (true, "''".into()); // it is not kept anywhere
                }
                values.push((name.to_owned(), value));
            }
            Ok(vec![Found { group: Group { name: String::new(), values }, active: true, password }])
        }

        fn wanted(&self, old: &Group, proxy: Proxy) -> Group {
            let a = proxy.addr();
            let (host, port) = (format!("'{}'", a.ip()), a.port().to_string());
            // The kind that is not wanted is emptied, so that nothing of the old
            // settings wins over ours.
            let none = ("''".to_owned(), "0".to_owned());
            let ours = (host, port);
            let ((http, http_port), (socks, socks_port)) = match proxy {
                Proxy::Http(_) => (ours, none),
                Proxy::Socks(_) => (none, ours),
            };
            with(
                old,
                &[
                    (KEYS[0], &http),
                    (KEYS[1], &http_port),
                    (KEYS[2], &http),
                    (KEYS[3], &http_port),
                    (KEYS[4], &socks),
                    (KEYS[5], &socks_port),
                    (MODE, "'manual'"),
                ],
            )
        }

        fn write(&self, now: &Group, new: &Group) -> Result<(), String> {
            let mut all: Vec<_> = changed(now, new).collect();
            if value(new, MODE) != "'manual'" {
                all.reverse(); // first turn it off
            }
            all.into_iter().try_for_each(|(name, value)| {
                let (schema, key) = key(name);
                (self.0)(&[TOOL, "set", schema, key, value]).map(drop)
            })
        }
    }

    #[cfg(test)]
    mod tests {
        use std::cell::RefCell;

        use super::*;

        thread_local! {
            static SET: RefCell<Vec<String>> = const { RefCell::new(Vec::new()) };
            static HOST: RefCell<String> = const { RefCell::new(String::new()) };
            static LOGIN: RefCell<String> = const { RefCell::new(String::new()) };
        }

        fn run(args: &[&str]) -> Result<String, String> {
            let text = match args {
                ["gsettings", "get", _, "host"] => HOST.with_borrow(Clone::clone),
                ["gsettings", "get", _, "port"] => "8080\n".into(),
                ["gsettings", "get", "org.gnome.system.proxy", "mode"] => "'auto'\n".into(),
                ["gsettings", "get", "org.gnome.system.proxy.http", "use-authentication"] => {
                    LOGIN.with_borrow(Clone::clone)
                }
                ["gsettings", "set", rest @ ..] => {
                    SET.with_borrow_mut(|set| set.push(rest.join(" ")));
                    String::new()
                }
                _ => panic!("{args:?}"),
            };
            Ok(text)
        }

        fn found(host: &str, login: &str) -> Result<Found, String> {
            HOST.set(host.into());
            LOGIN.set(login.into());
            Ok(Gnome(run).read()?.remove(0))
        }

        #[test]
        fn changes_and_puts_back() {
            let old = found("'proxy \"x\" я'\n", "false\n").unwrap();
            assert!(old.active && !old.password);
            let new = Gnome(run).wanted(&old.group, Proxy::Http("127.0.0.1:1056".parse().unwrap()));
            Gnome(run).write(&old.group, &new).unwrap();
            assert_eq!(
                SET.take(),
                [
                    "org.gnome.system.proxy.http host '127.0.0.1'",
                    "org.gnome.system.proxy.http port 1056",
                    "org.gnome.system.proxy.https host '127.0.0.1'",
                    "org.gnome.system.proxy.https port 1056",
                    "org.gnome.system.proxy.socks host ''",
                    "org.gnome.system.proxy.socks port 0",
                    "org.gnome.system.proxy mode 'manual'",
                ]
            );
            Gnome(run).write(&new, &old.group).unwrap();
            let set = SET.take();
            assert_eq!((set.len(), set[0].as_str()), (7, "org.gnome.system.proxy mode 'auto'"));
            assert_eq!(set[6], "org.gnome.system.proxy.http host 'proxy \"x\" я'");
        }

        #[test]
        fn socks_empties_the_http_proxies() {
            let old = found("'proxy'\n", "false\n").unwrap();
            let new = Gnome(run).wanted(&old.group, Proxy::Socks("127.0.0.1:1055".parse().unwrap()));
            Gnome(run).write(&old.group, &new).unwrap();
            assert_eq!(
                SET.take(),
                [
                    "org.gnome.system.proxy.http host ''",
                    "org.gnome.system.proxy.http port 0",
                    "org.gnome.system.proxy.https host ''",
                    "org.gnome.system.proxy.https port 0",
                    "org.gnome.system.proxy.socks host '127.0.0.1'",
                    "org.gnome.system.proxy.socks port 1055",
                    "org.gnome.system.proxy mode 'manual'",
                ]
            );
        }

        #[test]
        fn a_password_is_noticed_and_never_read() {
            assert!(found("''", "true\n").unwrap().password);
            let in_address = found("'me:secret@proxy'", "false\n").unwrap();
            assert!(in_address.password && !format!("{in_address:?}").contains("secret"));
            assert!(found("", "false").is_err() && found("a\nsecret", "false").is_err_and(|e| !e.contains("secret")));
        }
    }
}

/// The options of WinINET's API as numbers and texts.
pub mod windows {
    use super::*;

    pub const FLAGS: &str = "flags";
    pub const SERVER: &str = "server";
    pub const BYPASS: &str = "exceptions";
    /// PROXY_TYPE_DIRECT and PROXY_TYPE_PROXY, without the flags of PAC and
    /// automatic detection.
    const ON: &str = "3";

    pub fn found(flags: u32, server: String, bypass: String) -> Found {
        let password = server.contains('@');
        let server = if password { String::new() } else { server }; // it is not kept anywhere
        let values = pairs([(FLAGS, flags.to_string()), (SERVER, server), (BYPASS, bypass)]);
        Found { group: Group { name: String::new(), values }, active: true, password }
    }

    /// Without a protocol in the address the proxy is for all of them.
    pub fn wanted(old: &Group, proxy: Proxy) -> Group {
        // "socks=" makes it the proxy for SOCKS only, and the other protocols
        // then go direct: the user chose SOCKS5 for them, see proxy_pick.
        let server = match proxy {
            Proxy::Http(a) => a.to_string(),
            Proxy::Socks(a) => format!("socks={a}"),
        };
        with(old, &[(FLAGS, ON), (SERVER, &server)])
    }

    /// What to give to the API. It takes all three at once, so that nothing is
    /// lost whatever it does with those that it does not get.
    pub fn options(new: &Group) -> Result<(u32, String, String), String> {
        let flags = value(new, FLAGS).parse().map_err(|_| "the flags are not a number")?;
        Ok((flags, value(new, SERVER).to_owned(), value(new, BYPASS).to_owned()))
    }

    #[cfg(windows)]
    pub struct Windows;

    #[cfg(windows)]
    impl Os for Windows {
        fn read(&self) -> Result<Vec<Found>, String> {
            let (flags, server, bypass) = api::read()?;
            Ok(vec![found(flags, server, bypass)])
        }

        fn wanted(&self, old: &Group, proxy: Proxy) -> Group {
            wanted(old, proxy)
        }

        fn write(&self, now: &Group, new: &Group) -> Result<(), String> {
            if changed(now, new).next().is_none() {
                return Ok(());
            }
            let (flags, server, bypass) = options(new)?;
            api::write(flags, &server, &bypass)
        }
    }

    #[cfg(windows)]
    mod api {
        use std::ptr::{null, null_mut};

        use windows_sys::Win32::Foundation::GlobalFree;
        use windows_sys::Win32::Networking::WinInet::*;

        type Option = INTERNET_PER_CONN_OPTIONW;

        const SIZE: u32 = size_of::<INTERNET_PER_CONN_OPTION_LISTW>() as u32;

        fn list(options: &mut [Option]) -> INTERNET_PER_CONN_OPTION_LISTW {
            INTERNET_PER_CONN_OPTION_LISTW {
                dwSize: SIZE,
                pszConnection: null_mut(), // the LAN
                dwOptionCount: options.len() as u32,
                dwOptionError: 0,
                pOptions: options.as_mut_ptr(),
            }
        }

        fn failed(what: &str) -> String {
            format!("{what}: {}", std::io::Error::last_os_error())
        }

        /// Takes a text from the API and frees it.
        unsafe fn take(text: *mut u16) -> String {
            if text.is_null() {
                return String::new();
            }
            // SAFETY: the API's texts end with a zero, and belong to the caller.
            unsafe {
                let len = (0..).take_while(|&n| *text.add(n) != 0).count();
                let out = String::from_utf16_lossy(std::slice::from_raw_parts(text, len));
                GlobalFree(text.cast());
                out
            }
        }

        pub fn read() -> Result<(u32, String, String), String> {
            // What the user has chosen. The other flags also say what automatic
            // detection has found.
            let wanted = [INTERNET_PER_CONN_FLAGS_UI, INTERNET_PER_CONN_PROXY_SERVER, INTERNET_PER_CONN_PROXY_BYPASS];
            let mut options = wanted.map(|option| Option { dwOption: option, ..Default::default() });
            let mut list = list(&mut options);
            let mut size = SIZE;
            // SAFETY: the list and its options outlive the call. After it, the
            // union of each option has what was asked for.
            unsafe {
                let option = INTERNET_OPTION_PER_CONNECTION_OPTION;
                if InternetQueryOptionW(null(), option, (&raw mut list).cast(), &mut size) == 0 {
                    return Err(failed("InternetQueryOption"));
                }
                let [flags, server, bypass] = options;
                Ok((flags.Value.dwValue, take(server.Value.pszValue), take(bypass.Value.pszValue)))
            }
        }

        pub fn write(flags: u32, server: &str, bypass: &str) -> Result<(), String> {
            let wide = |text: &str| text.encode_utf16().chain([0]).collect::<Vec<u16>>();
            let (mut server, mut bypass) = (wide(server), wide(bypass));
            let text = |option, text: &mut Vec<u16>| Option {
                dwOption: option,
                Value: INTERNET_PER_CONN_OPTIONW_0 { pszValue: text.as_mut_ptr() },
            };
            let mut options = [
                Option { dwOption: INTERNET_PER_CONN_FLAGS, Value: INTERNET_PER_CONN_OPTIONW_0 { dwValue: flags } },
                text(INTERNET_PER_CONN_PROXY_SERVER, &mut server),
                text(INTERNET_PER_CONN_PROXY_BYPASS, &mut bypass),
            ];
            let list = list(&mut options);
            // SAFETY: the list, its options and the texts outlive the calls.
            unsafe {
                let option = INTERNET_OPTION_PER_CONNECTION_OPTION;
                if InternetSetOptionW(null(), option, (&raw const list).cast(), SIZE) == 0 {
                    return Err(failed("InternetSetOption"));
                }
                // Programs that run should read the settings again.
                for (option, name) in [
                    (INTERNET_OPTION_PROXY_SETTINGS_CHANGED, "PROXY_SETTINGS_CHANGED"),
                    (INTERNET_OPTION_REFRESH, "REFRESH"),
                ] {
                    if InternetSetOptionW(null(), option, null(), 0) == 0 {
                        return Err(failed(name));
                    }
                }
            }
            Ok(())
        }
    }

    #[cfg(test)]
    mod tests {
        use super::*;

        #[test]
        fn changes_and_puts_back() {
            let old = found(13, "http=10.0.0.1:8080".into(), "<local>;10.*".into());
            assert!(old.active && !old.password);
            let new = wanted(&old.group, Proxy::Http("127.0.0.1:1056".parse().unwrap()));
            assert_eq!(options(&new), Ok((3, "127.0.0.1:1056".into(), "<local>;10.*".into())));
            let socks = wanted(&old.group, Proxy::Socks("127.0.0.1:1055".parse().unwrap()));
            assert_eq!(options(&socks), Ok((3, "socks=127.0.0.1:1055".into(), "<local>;10.*".into())));
            assert_eq!(options(&old.group), Ok((13, "http=10.0.0.1:8080".into(), "<local>;10.*".into())));
            let empty = found(1, String::new(), String::new()).group;
            assert_eq!(options(&empty), Ok((1, String::new(), String::new())));
            assert!(options(&with(&empty, &[(FLAGS, "x")])).is_err());
        }

        #[test]
        fn a_password_is_not_kept() {
            let found = found(3, "http://me:secret@10.0.0.1:8080".into(), String::new());
            assert!(found.password && !format!("{found:?}").contains("secret"));
        }
    }
}

/// The real settings. This alone reads and changes nothing.
pub fn system() -> Box<dyn Os> {
    #[cfg(target_os = "macos")]
    return Box::new(mac::Mac(run));
    #[cfg(windows)]
    return Box::new(windows::Windows);
    #[cfg(target_os = "linux")]
    return Box::new(kde::Linux::new(run));
}

/// See [`Run`]. Only what it prints as an error is in the error.
#[cfg(not(windows))]
fn run(args: &[&str]) -> Result<String, String> {
    let mut command = std::process::Command::new(args[0]);
    let out = command.args(&args[1..]).stdin(std::process::Stdio::null()).output();
    let out = out.map_err(|e| format!("{}: {e}", args[0]))?;
    if out.status.success() {
        return String::from_utf8(out.stdout).map_err(|_| format!("{} {}: not text", args[0], args[1]));
    }
    // networksetup prints its errors to the normal output.
    let mut why = String::from_utf8_lossy(&out.stderr).trim().to_owned();
    if why.is_empty() && args[1].starts_with("-set") {
        why = String::from_utf8_lossy(&out.stdout).trim().to_owned();
    }
    Err(format!("{} {}: {}; {why}", args[0], args[1], out.status))
}
