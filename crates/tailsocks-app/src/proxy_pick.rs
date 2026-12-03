//! Which proxy of an account a program gets. SOCKS5 always comes first: it is
//! the main way and is always on. HTTP is used only where SOCKS5 cannot work,
//! and only if it is on. Otherwise the answer is the exact reason, never an
//! empty address and never a direct connection.
//!
//! The only case today: the proxies have a password and the program has no
//! SOCKS5 login (a Chromium browser, a profile that cannot hold a password, the
//! PAC file). HTTP asks for the password instead.

use std::net::SocketAddr;

use tailsocks_backend::Account;

/// What a program can do. Each one is a row of the table in the tests.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Client {
    /// A browser that we start with a profile of its own. A file or a command
    /// line cannot hold a password: with HTTP the browser asks for it.
    Browser,
    /// Programs that take the proxy from the environment. curl, git and others
    /// know a SOCKS5 login.
    Environment,
    /// The proxy of the system: a SOCKS5 setting has no login that could be
    /// put back, and some programs ignore it.
    System,
}

impl Client {
    pub fn socks_login(self) -> bool {
        matches!(self, Client::Environment)
    }
}

#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Pick {
    Socks(SocketAddr),
    Http(SocketAddr),
    /// The proxies have a password, this program has no SOCKS5 login, and the
    /// HTTP proxy is off. The user can turn it on.
    NeedsHttp,
    /// The layer sent no address that can be used.
    NoAddress,
}

pub fn pick(account: &Account, client: Client) -> Pick {
    let socks: Option<SocketAddr> = account.socks_addr.parse().ok();
    let http: Option<SocketAddr> = account.http_addr.parse().ok();
    if !account.options.proxy_auth || client.socks_login() {
        return socks.map_or(Pick::NoAddress, Pick::Socks);
    }
    if account.options.http_off || account.http_addr.is_empty() {
        return Pick::NeedsHttp;
    }
    http.map_or(Pick::NoAddress, Pick::Http)
}

/// The HTTP proxy is off.
pub fn http_off(account: &Account) -> bool {
    account.http_addr.is_empty() || account.options.http_off
}

#[cfg(test)]
mod tests {
    use super::*;

    fn account(http_off: bool, password: bool) -> Account {
        let mut a = Account {
            socks_addr: "127.0.0.1:1055".into(),
            http_addr: if http_off { String::new() } else { "127.0.0.1:1056".into() },
            http_port: 1056,
            ..Account::default()
        };
        (a.options.http_off, a.options.proxy_auth) = (http_off, password);
        a
    }

    const SOCKS: Pick = Pick::Socks(SocketAddr::new(std::net::IpAddr::V4(std::net::Ipv4Addr::LOCALHOST), 1055));
    const HTTP: Pick = Pick::Http(SocketAddr::new(std::net::IpAddr::V4(std::net::Ipv4Addr::LOCALHOST), 1056));

    /// client x HTTP off x password -> what it gets.
    #[test]
    fn the_table() {
        let table = [
            // client, http_off, password, answer
            (Client::Browser, false, false, SOCKS),
            (Client::Browser, true, false, SOCKS),
            (Client::Browser, false, true, HTTP),
            (Client::Browser, true, true, Pick::NeedsHttp),
            (Client::System, false, false, SOCKS),
            (Client::System, true, false, SOCKS),
            (Client::System, false, true, HTTP),
            (Client::System, true, true, Pick::NeedsHttp),
            (Client::Environment, false, false, SOCKS),
            (Client::Environment, true, false, SOCKS),
            (Client::Environment, false, true, SOCKS),
            (Client::Environment, true, true, SOCKS),
        ];
        for (client, off, password, want) in table {
            assert_eq!(pick(&account(off, password), client), want, "{client:?} off={off} password={password}");
        }
    }

    #[test]
    fn an_empty_address_is_never_used() {
        let mut a = account(false, false);
        a.socks_addr.clear();
        assert_eq!(pick(&a, Client::Browser), Pick::NoAddress);
        // A password and an empty HTTP address, although the option says on:
        // an older layer, or a view that is not complete yet.
        let mut a = account(false, true);
        a.http_addr.clear();
        assert_eq!(pick(&a, Client::Browser), Pick::NeedsHttp);
    }
}
