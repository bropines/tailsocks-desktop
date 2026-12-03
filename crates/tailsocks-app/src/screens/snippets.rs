//! Ready-made settings for other programs. None of them has the password of
//! the proxies. Where a program wants it, the notes say how to enter it.

use tailsocks_backend::{Account, Node};

use super::copy::host;
use super::nodes;
use crate::proxy_pick::{Client, Pick, http_off, pick};
use crate::ssh::{self, Cli};

#[derive(Debug, PartialEq)]
pub struct Snippet {
    /// The message that names it.
    pub what: &'static str,
    pub text: String,
    /// Messages that say how to use it.
    pub notes: Vec<&'static str>,
}

/// What the user replaces in an address if the proxy wants a password.
const LOGIN: &str = "USER:PASSWORD@";
/// What never goes through the proxy. It would not connect to this computer.
const DIRECT: &str = "localhost,127.0.0.1,::1";

/// Which devices the settings of ssh are for: all that have the domain of the
/// tailnet, or only this one.
fn hosts(account: &Account, node: &Node) -> Option<String> {
    let domain = nodes::domain(account);
    let plain =
        |label: &str| !label.is_empty() && label.chars().all(|c| c.is_ascii_alphanumeric() || c == '-' || c == '_');
    if !domain.is_empty() && domain.split('.').all(plain) {
        return Some(format!("*.{domain}"));
    }
    host(node).map(str::to_owned)
}

fn ssh_settings(account: &Account, node: &Node, cli: Option<&Cli>, windows: bool) -> Option<Snippet> {
    let hosts = hosts(account, node)?;
    let snippet = |proxy: &str, notes| Snippet { what: "apps-ssh", text: ssh::config(&hosts, proxy), notes };
    if let Some(proxy) = cli.and_then(|cli| ssh::proxy_command(cli, &account.id, windows)) {
        return Some(snippet(&proxy, vec!["apps-ssh-note"]));
    }
    // nc cannot send a password, and Windows has none.
    let nc = format!("nc -X 5 -x {} %h %p", account.socks_addr);
    (!windows && !account.options.proxy_auth).then(|| snippet(&nc, vec!["apps-ssh-note", "devices-ssh-nc"]))
}

/// `node` is an example. Without one there are no settings for ssh and curl.
/// `cli` must be there, as a file.
pub fn snippets(account: &Account, node: Option<&Node>, cli: Option<&Cli>, windows: bool) -> Vec<Snippet> {
    let password = account.options.proxy_auth;
    // They all know a SOCKS5 login, so this is SOCKS5 whenever there is an address.
    let Pick::Socks(socks_addr) = pick(account, Client::Environment) else {
        return Vec::new(); // no address: nothing to copy, and nothing empty
    };
    let mut out = Vec::new();
    if let Some(node) = node {
        out.extend(ssh_settings(account, node, cli, windows));
        if let Some(host) = host(node) {
            // In PowerShell 5 "curl" alone is another program.
            let curl = if windows { "curl.exe" } else { "curl" };
            // Without a password in the arguments curl asks for it.
            let user = if password { " --proxy-user tailsocks" } else { "" };
            let host = if host.contains(':') { format!("[{host}]") } else { host.to_owned() };
            // SOCKS5 first, and curl also asks the names through it.
            out.push(Snippet {
                what: "apps-curl",
                text: format!("{curl} -x socks5h://{socks_addr}{user} \"http://{host}/\"\n"),
                notes: if password { vec!["apps-curl-password"] } else { vec![] },
            });
        }
    }
    let login = if password { LOGIN } else { "" };
    let socks = format!("socks5h://{login}{socks_addr}");
    // Only with the HTTP proxy on: for programs that ignore ALL_PROXY.
    let http = (!http_off(account)).then(|| format!("http://{login}{}", account.http_addr));
    let mut notes = vec!["apps-env-note", "apps-env-all"];
    if http.is_none() {
        notes.push("apps-env-no-http");
    }
    if password {
        notes.push("apps-env-password");
    }
    let mut add = |what, line: fn(&str, &str) -> String, names: &[&str]| {
        let value = |name: &str| match name.to_ascii_uppercase().as_str() {
            "NO_PROXY" => DIRECT.to_owned(),
            "ALL_PROXY" => socks.clone(),
            _ => http.clone().unwrap_or_default(),
        };
        let names = names.iter().filter(|name| {
            http.is_some() || name.eq_ignore_ascii_case("ALL_PROXY") || name.eq_ignore_ascii_case("NO_PROXY")
        });
        let text = names.map(|name| line(name, &value(name)) + "\n").collect();
        out.push(Snippet { what, text, notes: notes.clone() });
    };
    // Windows does not tell names with large and small letters apart. Elsewhere
    // some programs only know one kind.
    let names = ["ALL_PROXY", "HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY"];
    let both =
        ["all_proxy", "http_proxy", "https_proxy", "no_proxy", "ALL_PROXY", "HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY"];
    if windows {
        add("apps-env-powershell", |name, value| format!("$env:{name} = '{value}'"), &names);
        add("apps-env-cmd", |name, value| format!("set \"{name}={value}\""), &names);
        add("apps-env-sh", |name, value| format!("export {name}='{value}'"), &names);
    } else {
        add("apps-env-sh", |name, value| format!("export {name}='{value}'"), &both);
        add("apps-env-powershell", |name, value| format!("$env:{name} = '{value}'"), &both);
    }
    out
}

#[cfg(test)]
mod tests {
    use super::super::nodes::testing::{account, node};
    use super::*;

    fn test_account() -> Account {
        Account { id: "0123456789ab".into(), http_addr: "127.0.0.1:1056".into(), ..account(1) }
    }

    fn get(all: &[Snippet], what: &str) -> Option<String> {
        all.iter().find(|s| s.what == what).map(|s| s.text.clone())
    }

    #[test]
    fn every_form() {
        let a = test_account();
        let n = node("n1", "phone", "android", 4, true);
        let cli = Cli { program: "/opt/tailsocks".into(), root: None };
        let unix = snippets(&a, Some(&n), Some(&cli), false);
        assert_eq!(
            get(&unix, "apps-ssh").unwrap(),
            "Host *.example.ts.net\n    ProxyCommand /opt/tailsocks nc 0123456789ab %h %p\n"
        );
        assert_eq!(
            get(&unix, "apps-curl").unwrap(),
            "curl -x socks5h://127.0.0.1:1055 \"http://phone.example.ts.net/\"\n"
        );
        let sh = get(&unix, "apps-env-sh").unwrap();
        assert_eq!(sh.lines().next(), Some("export all_proxy='socks5h://127.0.0.1:1055'"));
        assert!(sh.lines().any(|l| l == "export http_proxy='http://127.0.0.1:1056'"), "{sh}");
        assert_eq!(sh.lines().last(), Some("export NO_PROXY='localhost,127.0.0.1,::1'"));
        assert_eq!((sh.lines().count(), get(&unix, "apps-env-cmd")), (8, None));

        let cli = Cli { program: r"C:\Program Files\TailSocks\tailsocks.exe".into(), root: None };
        let windows = snippets(&a, Some(&n), Some(&cli), true);
        assert_eq!(
            get(&windows, "apps-ssh").unwrap(),
            "Host *.example.ts.net\n    \
             ProxyCommand \"C:\\Program Files\\TailSocks\\tailsocks.exe\" nc 0123456789ab %h %p\n"
        );
        assert!(get(&windows, "apps-curl").unwrap().starts_with("curl.exe -x "));
        assert_eq!(
            get(&windows, "apps-env-powershell").unwrap(),
            "$env:ALL_PROXY = 'socks5h://127.0.0.1:1055'\n$env:HTTP_PROXY = 'http://127.0.0.1:1056'\n$env:HTTPS_PROXY = 'http://127.0.0.1:1056'\n\
             $env:NO_PROXY = 'localhost,127.0.0.1,::1'\n"
        );
        assert_eq!(
            get(&windows, "apps-env-cmd").unwrap().lines().next(),
            Some("set \"ALL_PROXY=socks5h://127.0.0.1:1055\"")
        );
    }

    /// The real sh reads what was copied.
    #[cfg(unix)]
    #[test]
    fn sh_sets_the_variables() {
        let text = get(&snippets(&test_account(), None, None, false), "apps-env-sh").unwrap();
        let out = std::process::Command::new("/bin/sh")
            .args(["-c", &(text + "env")])
            .env_clear()
            .env("PATH", "/usr/bin:/bin")
            .output()
            .unwrap();
        let out = String::from_utf8(out.stdout).unwrap();
        for line in [
            "all_proxy=socks5h://127.0.0.1:1055",
            "https_proxy=http://127.0.0.1:1056",
            "no_proxy=localhost,127.0.0.1,::1",
        ] {
            assert!(out.lines().any(|l| l == line), "{out}");
        }
    }

    /// There is only a place for it, and the notes say where it comes from.
    #[test]
    fn no_snippet_has_a_password() {
        let mut a = test_account();
        a.options.proxy_auth = true;
        let n = node("n1", "phone", "android", 4, true);
        let cli = Cli { program: "/opt/tailsocks".into(), root: None };
        for windows in [false, true] {
            let all = snippets(&a, Some(&n), Some(&cli), windows);
            assert!(get(&all, "apps-curl").unwrap().contains(" --proxy-user tailsocks \""), "curl asks for it");
            for s in &all {
                match s.what {
                    "apps-ssh" => assert!(s.text.contains("nc 0123456789ab"), "our program knows it"),
                    "apps-curl" => assert!(s.notes.contains(&"apps-curl-password")),
                    _ => {
                        assert!(
                            s.text.contains("'socks5h://USER:PASSWORD@127.0.0.1:1055'") || s.what == "apps-env-cmd"
                        );
                        assert!(s.text.contains("USER:PASSWORD@127.0.0.1:1056"), "{}", s.text);
                        assert!(s.notes.contains(&"apps-env-password"));
                    }
                }
            }
            assert_eq!(get(&snippets(&a, Some(&n), None, windows), "apps-ssh"), None, "nc cannot send it");
        }
    }

    /// ALL_PROXY always; HTTP(S)_PROXY only with the HTTP proxy on, and never
    /// with an empty address.
    #[test]
    fn the_http_variables_need_the_http_proxy() {
        let mut a = test_account();
        a.http_addr.clear();
        a.options.http_off = true;
        for windows in [false, true] {
            let all = snippets(&a, None, None, windows);
            for s in all.iter().filter(|s| s.what.starts_with("apps-env")) {
                assert!(s.text.to_ascii_uppercase().contains("ALL_PROXY"), "{}", s.text);
                assert!(!s.text.to_ascii_uppercase().contains("HTTP"), "{}", s.text);
                assert!(!s.text.contains("''") && !s.text.contains("=\""), "{}", s.text);
                assert!(s.notes.contains(&"apps-env-no-http"));
            }
        }
        let on = snippets(&test_account(), None, None, false);
        assert!(on.iter().all(|s| !s.notes.contains(&"apps-env-no-http")));
    }

    #[test]
    fn untrusted_names_are_in_no_snippet() {
        let n = Node { name: "$(reboot)\nHost *".into(), ..node("n1", "x", "linux", 4, true) };
        for domain in ["", "$(reboot)", "a b", "a\nProxyCommand x", "*", "a..b", "a.%h", "пример"] {
            let mut a = test_account();
            a.node.as_mut().unwrap().name = format!("laptop.{domain}");
            let all = snippets(&a, Some(&n), None, false);
            let ssh = get(&all, "apps-ssh").unwrap();
            assert_eq!(ssh, "Host 100.64.0.4\n    ProxyCommand nc -X 5 -x 127.0.0.1:1055 %h %p\n", "{domain:?}");
            assert!(all.iter().all(|s| !s.text.contains("reboot")), "{all:?}");
        }
        let unknown = Node { ips: vec![], ..n };
        let mut a = test_account();
        a.node = None;
        let all = snippets(&a, Some(&unknown), None, false);
        assert_eq!((get(&all, "apps-ssh"), get(&all, "apps-curl")), (None, None));
        assert!(get(&all, "apps-env-sh").is_some());
        assert_eq!(get(&snippets(&test_account(), Some(&unknown), None, true), "apps-ssh"), None);
    }
}
