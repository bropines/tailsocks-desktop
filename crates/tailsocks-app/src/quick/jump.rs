//! The Jump List of Windows: the menu of the app's button in the taskbar.
//! Windows keeps it in the user's own folder, with the names of the accounts.
//! An app that quits removes it. After a crash it stays, and then its items
//! do nothing but open the app, see [`super`].

use std::sync::{Arc, Mutex, mpsc};
use std::time::Duration;

use super::Quick;

/// How long the end of the app may take because of the Explorer.
const LIMIT: Duration = Duration::from_secs(2);

pub type Tasks = Vec<(String, Quick)>;

/// Shows the tasks, or removes the list if there are none.
pub type Show = Arc<dyn Fn(&Tasks) -> Result<(), String> + Send + Sync>;

/// Keeps the list up to date on other threads: the Explorer may take its time.
pub struct Jump {
    show: Show,
    /// What it should have.
    wanted: Option<Tasks>,
    next: Arc<Mutex<Option<Tasks>>>,
    /// So that an older list is never shown after a newer one.
    one: Arc<Mutex<()>>,
}

impl Jump {
    #[cfg(windows)]
    pub fn real() -> Option<Jump> {
        Some(Jump::new(Arc::new(win::show)))
    }

    #[cfg(not(windows))]
    pub fn real() -> Option<Jump> {
        None
    }

    #[cfg_attr(not(any(windows, test)), allow(dead_code))]
    pub fn new(show: Show) -> Jump {
        Jump { show, wanted: None, next: Arc::default(), one: Arc::default() }
    }

    /// Does nothing if nothing has changed. `failed` is called on another
    /// thread. The next change is another try.
    pub fn update(&mut self, tasks: Tasks, failed: impl FnOnce(String) + Send + 'static) {
        if self.wanted.as_ref() == Some(&tasks) {
            return;
        }
        self.wanted = Some(tasks.clone());
        *self.next.lock().unwrap() = Some(tasks);
        let (show, next, one) = (self.show.clone(), self.next.clone(), self.one.clone());
        std::thread::spawn(move || {
            let _one = one.lock().unwrap_or_else(|e| e.into_inner());
            let Some(tasks) = next.lock().unwrap().take() else { return }; // an earlier thread has shown it
            if let Err(why) = show(&tasks) {
                failed(why);
            }
        });
    }

    /// Removes it, after everything that still runs, but the app does not wait
    /// longer than [`LIMIT`] for it. Nobody is there to read an error, and old
    /// items do nothing.
    pub fn end(&mut self) {
        if self.wanted.take().is_none_or(|tasks| tasks.is_empty()) {
            return;
        }
        *self.next.lock().unwrap() = None;
        let (show, one) = (self.show.clone(), self.one.clone());
        let (done, wait) = mpsc::channel();
        std::thread::spawn(move || {
            let _one = one.lock().unwrap_or_else(|e| e.into_inner());
            let _ = done.send(show(&Vec::new()));
        });
        let _ = wait.recv_timeout(LIMIT);
    }
}

#[cfg(windows)]
mod win {
    use windows::Win32::Foundation::PROPERTYKEY;
    use windows::Win32::System::Com::StructuredStorage::PROPVARIANT;
    use windows::Win32::System::Com::{
        CLSCTX_INPROC_SERVER, COINIT_APARTMENTTHREADED, CoCreateInstance, CoInitializeEx, CoUninitialize,
    };
    use windows::Win32::UI::Shell::Common::{IObjectArray, IObjectCollection};
    use windows::Win32::UI::Shell::PropertiesSystem::IPropertyStore;
    use windows::Win32::UI::Shell::{
        DestinationList, EnumerableObjectCollection, ICustomDestinationList, IShellLinkW, ShellLink,
    };
    use windows::core::{GUID, HSTRING, Interface, PCWSTR, Result};

    use super::Tasks;
    use crate::general::login_item;

    /// `PKEY_Title`, whose own feature is large.
    const TITLE: PROPERTYKEY = PROPERTYKEY { fmtid: GUID::from_u128(0xf29f85e0_4ff9_1068_ab91_08002b27b3d9), pid: 2 };

    pub fn show(tasks: &Tasks) -> std::result::Result<(), String> {
        let program = login_item::own_program().map_err(|e| e.to_string())?;
        let program = HSTRING::from(program.as_path());
        // SAFETY: an apartment that could be made is ended after the last use
        // of COM, which is all in `write`. No other thread has its objects.
        unsafe {
            CoInitializeEx(None, COINIT_APARTMENTTHREADED).ok().map_err(|e| e.to_string())?;
            let result = write(tasks, &program);
            CoUninitialize();
            result.map_err(|e| e.to_string())
        }
    }

    /// For the app's own ID, which Windows makes from its path, as for its
    /// window.
    ///
    /// # Safety
    /// The thread must have an apartment.
    unsafe fn write(tasks: &Tasks, program: &HSTRING) -> Result<()> {
        // SAFETY: all texts are valid during the calls.
        unsafe {
            let list: ICustomDestinationList = CoCreateInstance(&DestinationList, None, CLSCTX_INPROC_SERVER)?;
            if tasks.is_empty() {
                return list.DeleteList(PCWSTR::null());
            }
            let mut slots = 0;
            // There are only tasks, and those cannot be removed by the user.
            let _removed: IObjectArray = list.BeginList(&mut slots)?;
            let all: IObjectCollection = CoCreateInstance(&EnumerableObjectCollection, None, CLSCTX_INPROC_SERVER)?;
            for (title, quick) in tasks {
                let link: IShellLinkW = CoCreateInstance(&ShellLink, None, CLSCTX_INPROC_SERVER)?;
                link.SetPath(program)?;
                link.SetArguments(&HSTRING::from(format!("--do {}", quick.code())))?;
                link.SetIconLocation(program, 0)?;
                let store: IPropertyStore = link.cast()?;
                store.SetValue(&TITLE, &PROPVARIANT::from(title.as_str()))?;
                store.Commit()?;
                all.AddObject(&link)?;
            }
            list.AddUserTasks(&all.cast::<IObjectArray>()?)?;
            list.CommitList()
        }
    }
}

#[cfg(test)]
mod tests {
    use std::sync::mpsc;
    use std::time::Duration;

    use super::*;

    fn tasks(n: usize) -> Tasks {
        vec![(format!("{n}"), Quick::parse("show").unwrap())]
    }

    #[test]
    fn the_newest_list_is_shown_once_and_removed_at_the_end() {
        let (tx, shown) = mpsc::channel();
        let (go, wait) = mpsc::channel::<()>();
        let wait = Mutex::new(wait);
        let show = move |tasks: &Tasks| {
            tx.send(tasks.clone()).unwrap();
            wait.lock().unwrap().recv().map_err(|e| e.to_string())
        };
        let mut jump = Jump::new(Arc::new(show));
        let next = || shown.recv_timeout(Duration::from_secs(5)).unwrap();
        jump.end(); // there is none
        let nothing = |why: String| panic!("{why}");
        jump.update(tasks(0), nothing);
        assert_eq!(next(), tasks(0));
        for n in [0, 1, 2, 3, 3] {
            jump.update(tasks(n), nothing); // while Windows is busy
        }
        go.send(()).unwrap();
        assert_eq!(next(), tasks(3));
        go.send(()).unwrap();
        go.send(()).unwrap();
        jump.end();
        assert_eq!(next(), Vec::new());
        assert!(shown.try_recv().is_err());
    }

    #[test]
    fn a_failure_is_told() {
        let (tx, failed) = mpsc::channel();
        let mut jump = Jump::new(Arc::new(|_| Err("no taskbar".into())));
        jump.update(tasks(0), move |why| tx.send(why).unwrap());
        assert_eq!(failed.recv_timeout(Duration::from_secs(5)), Ok("no taskbar".into()));
    }
}
