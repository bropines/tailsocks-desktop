//! "Copy as…" of a device.

use eframe::egui::{Button, Ui};
use tailsocks_backend::protocol::Service;
use tailsocks_backend::{Account, Node};

use super::nodes;
use super::qr::show::web;
use crate::ssh::{self, Cli, Shell};
use crate::ui::Cx;

/// How ssh gets to the devices of an account.
struct Ssh<'a> {
    /// The ID.
    account: &'a str,
    socks_addr: &'a str,
    /// `None` if there is no `tailsocks` program.
    cli: Option<&'a Cli>,
    /// The proxy wants a password, which nc cannot send but `tailsocks nc` can.
    password: bool,
    windows: bool,
}

/// What can be copied.
#[derive(Debug, PartialEq)]
struct Copy {
    /// The message that names it.
    what: &'static str,
    text: String,
    /// Messages that say what it needs.
    notes: Vec<&'static str>,
}

/// A name or an address that is safe in a command and in a URL. Without a DNS
/// name the layer sends the host name. Nothing finds a device by that, and its
/// owner may have put anything in it, even something that a shell would run.
pub fn host(node: &Node) -> Option<&str> {
    if is_dns(&node.name) { Some(&node.name) } else { ip(node, false).or(ip(node, true)) }
}

/// It can also look like an address.
pub fn is_dns(name: &str) -> bool {
    name.contains('.')
        && name.starts_with(|c: char| c.is_ascii_alphanumeric())
        && name.chars().all(|c| c.is_ascii_alphanumeric() || "-_.".contains(c))
}

fn ip(node: &Node, v6: bool) -> Option<&str> {
    node.ips.iter().map(String::as_str).find(|ip| ip.contains(':') == v6)
}

/// Whether there is an SSH command that could work. Without the `tailsocks`
/// program and with a password only Windows has one: its command expects that
/// the user has set up the proxy.
fn has_ssh(ssh: &Ssh, node: &Node) -> bool {
    let with_cli = |host| {
        let shells = if ssh.windows { &[Shell::Cmd, Shell::Pwsh][..] } else { &[Shell::Sh] };
        ssh.cli.is_some_and(|cli| shells.iter().any(|&s| ssh::command(cli, ssh.account, host, s).is_some()))
    };
    !ssh.password || ssh.windows || host(node).is_none_or(with_cli)
}

fn copies(node: &Node, domain: &str, ssh: &Ssh) -> Vec<Copy> {
    let mut out = Vec::new();
    let mut add = |what, text: String, notes| out.push(Copy { what, text, notes });
    let short = nodes::short_name(node, domain);
    add("devices-copy-name", short.to_owned(), vec![]);
    if short != node.name {
        add("devices-copy-full-name", node.name.clone(), vec![]);
    }
    for (what, v6) in [("devices-copy-ipv4", false), ("devices-copy-ipv6", true)] {
        if let Some(ip) = ip(node, v6) {
            add(what, ip.to_owned(), vec![]);
        }
    }
    let Some(host) = host(node) else { return out };
    let in_url = if host.contains(':') { format!("[{host}]") } else { host.to_owned() };
    add("nodes-copy-http", format!("http://{in_url}/"), vec!["nodes-url-note"]);
    add("nodes-copy-https", format!("https://{in_url}/"), vec!["nodes-url-note"]);

    let shells: &[_] = if ssh.windows {
        &[("nodes-copy-ssh-cmd", Shell::Cmd), ("nodes-copy-ssh-powershell", Shell::Pwsh)]
    } else {
        &[("devices-copy-ssh", Shell::Sh)]
    };
    let mut found = false;
    for &(what, shell) in shells {
        if let Some(text) = ssh.cli.and_then(|cli| ssh::command(cli, ssh.account, host, shell)) {
            let note = if ssh.windows { "nodes-ssh-windows-note" } else { "nodes-ssh-note" };
            add(what, text, vec![note]);
            found = true;
        }
    }
    if !found && ssh.windows {
        // Windows comes with no program that could use the proxy.
        add("devices-copy-ssh", format!("ssh {host}"), vec!["nodes-ssh-missing", "devices-ssh-windows"]);
    } else if !found && !ssh.password {
        let text = format!("ssh -o ProxyCommand='nc -X 5 -x {} %h %p' {host}", ssh.socks_addr);
        add("devices-copy-ssh", text, vec!["nodes-ssh-missing", "devices-ssh-nc"]);
    }
    out
}

/// The addresses of the pages that the device says it has, with their ports.
/// The usual two are in [`copies`].
fn pages(node: &Node, services: &[Service]) -> Vec<(u16, String)> {
    let Some(host) = host(node) else { return Vec::new() };
    let host = if host.contains(':') { format!("[{host}]") } else { host.to_owned() };
    let others = services.iter().map(|service| service.port).filter(|port| !matches!(port, 80 | 443));
    others.map(|port| (port, web(&host, port))).collect()
}

/// More for [`menu`], which is only known about the device that is open.
pub fn services(ui: &mut Ui, cx: &Cx, account: &Account, node: &Node, services: &[Service]) {
    for (port, text) in pages(node, services) {
        let title = cx.i18n.tf("device-qr-service", &[("port", port.to_string().into())]);
        let note = cx.i18n.tf("nodes-url-note", &[("proxy", account.socks_addr.as_str().into())]);
        if ui.button(title).on_hover_text(format!("{text}\n\n{note}")).clicked() {
            ui.copy_text(text);
            ui.close();
        }
    }
}

pub fn menu(ui: &mut Ui, cx: &Cx, cli: Option<&Cli>, account: &Account, node: &Node) {
    let ssh = Ssh {
        account: &account.id,
        socks_addr: &account.socks_addr,
        cli: cli.filter(|cli| cli.program.is_file()),
        password: account.options.proxy_auth,
        windows: cfg!(windows),
    };
    for copy in copies(node, nodes::domain(account), &ssh) {
        let mut tooltip = copy.text.clone();
        for note in copy.notes {
            tooltip += "\n\n";
            tooltip += &cx.i18n.tf(note, &[("proxy", account.socks_addr.as_str().into())]);
        }
        if ui.add(Button::new(cx.t(copy.what))).on_hover_text(tooltip).clicked() {
            ui.copy_text(copy.text);
            ui.close();
        }
    }
    if !has_ssh(&ssh, node) {
        ui.weak(cx.t("protection-ssh"));
    }
}

#[cfg(test)]
mod tests {
    use super::super::nodes::testing::node;
    use super::*;

    fn pairs(node: &Node, domain: &str, ssh: &Ssh) -> Vec<(&'static str, String)> {
        copies(node, domain, ssh).into_iter().map(|c| (c.what, c.text)).collect()
    }

    fn with(cli: Option<&Cli>, windows: bool) -> Ssh<'_> {
        Ssh { account: "0123456789ab", socks_addr: "127.0.0.1:1055", cli, password: false, windows }
    }

    /// Only `tailsocks nc` can send a password.
    #[test]
    fn with_a_password_ssh_needs_our_program() {
        let n = node("n1", "phone", "android", 4, true);
        let cli = Cli { program: "/opt/tailsocks".into(), root: None };
        for (cli, windows, has) in
            [(None, false, false), (Some(&cli), false, true), (None, true, true), (Some(&cli), true, true)]
        {
            let ssh = Ssh { password: true, ..with(cli, windows) };
            let all = pairs(&n, "example.ts.net", &ssh);
            let commands: Vec<_> = all.iter().filter(|(_, text)| text.starts_with("ssh ")).collect();
            assert_eq!((has_ssh(&ssh, &n), commands.is_empty()), (has, !has), "{windows}: {commands:?}");
            assert!(commands.iter().all(|(_, text)| !text.contains("nc -X 5")), "{commands:?}");
            assert!(has_ssh(&Ssh { password: false, ..ssh }, &n));
        }
    }

    #[test]
    fn copies_every_form() {
        let n = node("n1", "phone", "android", 4, true);
        let cli = Cli { program: "/opt/tailsocks".into(), root: None };
        let mut expected = vec![
            ("devices-copy-name", "phone".to_owned()),
            ("devices-copy-full-name", "phone.example.ts.net".into()),
            ("devices-copy-ipv4", "100.64.0.4".into()),
            ("devices-copy-ipv6", "fd7a:115c:a1e0::4".into()),
            ("nodes-copy-http", "http://phone.example.ts.net/".into()),
            ("nodes-copy-https", "https://phone.example.ts.net/".into()),
            (
                "devices-copy-ssh",
                "ssh -o 'ProxyCommand=/opt/tailsocks nc 0123456789ab %h %p' phone.example.ts.net".into(),
            ),
        ];
        assert_eq!(pairs(&n, "example.ts.net", &with(Some(&cli), false)), expected);

        // Without the program, the old command, and it says so.
        expected[6].1 = "ssh -o ProxyCommand='nc -X 5 -x 127.0.0.1:1055 %h %p' phone.example.ts.net".into();
        assert_eq!(pairs(&n, "example.ts.net", &with(None, false)), expected);
        for windows in [false, true] {
            assert!(copies(&n, "", &with(None, windows)).pop().unwrap().notes.contains(&"nodes-ssh-missing"));
        }
        assert_eq!(pairs(&n, "example.ts.net", &with(None, true))[6].1, "ssh phone.example.ts.net");

        let windows: Vec<_> = pairs(&n, "example.ts.net", &with(Some(&cli), true)).drain(6..).map(|c| c.0).collect();
        assert_eq!(windows, ["nodes-copy-ssh-cmd", "nodes-copy-ssh-powershell"]);

        let shared = Node { name: "pc.other.ts.net".into(), ips: vec![], ..n };
        let names: Vec<_> = pairs(&shared, "example.ts.net", &with(None, false)).into_iter().map(|c| c.0).collect();
        let expected = ["devices-copy-name", "nodes-copy-http", "nodes-copy-https", "devices-copy-ssh"];
        assert_eq!(names, expected, "no second name and no address");
    }

    /// Nothing but a checked host and the port is in them.
    #[test]
    fn copies_the_pages_that_the_device_says_it_has() {
        let n = node("n1", "phone", "android", 4, true);
        let all = [80, 443, 3000, 8443].map(|port| Service { port, name: "$(reboot)".into() });
        let expected = [
            (3000, "http://phone.example.ts.net:3000/".to_owned()),
            (8443, "https://phone.example.ts.net:8443/".to_owned()),
        ];
        assert_eq!(pages(&n, &all), expected);
        let v6 = Node { name: "a/b".into(), ips: vec!["fd7a::1".into()], ..n };
        assert_eq!(pages(&v6, &all)[0].1, "http://[fd7a::1]:3000/");
        assert!(pages(&Node::default(), &all).is_empty());
    }

    #[test]
    fn a_name_that_is_not_a_dns_name_is_in_no_command_and_no_url() {
        let cli = Cli { program: "/opt/tailsocks".into(), root: None };
        let all = |name: &str, ips: &[&str], cli, windows| {
            let ips = ips.iter().map(|ip| ip.to_string()).collect();
            let all = pairs(&Node { name: name.into(), ips, ..Node::default() }, "", &with(cli, windows));
            all.into_iter().filter(|c| c.0.contains("ssh") || c.0.contains("http")).map(|c| c.1).collect::<Vec<_>>()
        };
        for name in
            ["Bob's phone", "laptop", "$(reboot).example", "-oProxyCommand=x.example", "a.b/c", "a.b@c", "", "%h.x"]
        {
            for (cli, windows) in [(Some(&cli), false), (Some(&cli), true), (None, false), (None, true)] {
                let all = all(name, &["fd7a::1", "100.64.0.1"], cli, windows);
                assert_eq!(all[..2], ["http://100.64.0.1/", "https://100.64.0.1/"]);
                for text in &all[2..] {
                    assert!(text.trim_end_matches(" }").ends_with(" 100.64.0.1"), "{name}: {text}");
                    assert!(name.is_empty() || !text.contains(name), "{name}: {text}");
                }
            }
        }
        let v6 = all("laptop", &["fd7a::1"], None, true);
        assert_eq!(v6, ["http://[fd7a::1]/", "https://[fd7a::1]/", "ssh fd7a::1"]);
        assert!(all("laptop", &[], Some(&cli), false).is_empty());
    }
}
