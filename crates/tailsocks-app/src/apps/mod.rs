//! How other programs of the user get to use the proxies. Everything here
//! that changes the system is behind a trait, and runs only after a click.

pub mod browser;
pub mod system_proxy;
mod system_proxy_os;

use std::path::{Path, PathBuf};
use std::sync::Arc;

use browser::Browsers;
use system_proxy::SystemProxy;

/// The shell and the screens share it.
#[derive(Clone)]
pub struct Apps {
    pub browsers: Arc<dyn Browsers>,
    /// The folder for the profiles. It is next to the accounts and not in
    /// them, because an open browser could keep the keys from being deleted.
    pub profiles: PathBuf,
    /// `None` with another data folder than the default one.
    pub system_proxy: Option<Arc<SystemProxy>>,
}

impl Apps {
    /// For demos and tests. Nothing in the system is read or changed.
    pub fn pretended() -> Apps {
        Apps {
            browsers: Arc::new(browser::Pretended),
            profiles: "browsers".into(),
            system_proxy: Some(Arc::new(SystemProxy::pretended())),
        }
    }

    /// `first` means that this is the first app with this data folder, and
    /// `default_root` that it is the default one.
    pub fn open(root: &Path, first: bool, default_root: bool) -> Apps {
        let system_proxy = default_root.then(|| Arc::new(SystemProxy::open(system_proxy::system(), root, first)));
        // The browser may start in another folder.
        let root = std::path::absolute(root).unwrap_or_else(|_| root.into());
        Apps { browsers: Arc::new(browser::Real), profiles: root.join("browsers"), system_proxy }
    }

    /// The ID of the account that the system's proxy was turned on for, until
    /// it is put back.
    pub fn system_proxy_account(&self) -> Option<String> {
        self.system_proxy_for().map(|(id, _)| id)
    }

    /// Also the address that it was turned on with. The account may have
    /// another one now.
    pub fn system_proxy_for(&self) -> Option<(String, system_proxy::Proxy)> {
        self.system_proxy.as_ref()?.account().ok().flatten()
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_system_proxy_is_only_for_the_default_folder() {
        let root = std::env::temp_dir().join(format!("tailsocks-apps-{}", std::process::id()));
        let apps = Apps::open(&root, true, false);
        assert!(apps.system_proxy.is_none() && apps.system_proxy_account().is_none());
        assert!(!root.exists(), "nothing is written");
    }
}
