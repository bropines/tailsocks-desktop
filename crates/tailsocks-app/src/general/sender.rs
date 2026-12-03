//! Shows a notification of the system. These are the parts under notify-rust,
//! without notify-rust itself: on macOS it may lose clicks (it gives up if the
//! window is just being drawn) and also links an old API of Apple, and on
//! Linux it needs a second version of zbus.
//!
//! - **macOS**: needs an app bundle that is signed at least ad hoc, as
//!   package.sh makes it, and the user's permission. It is not for a program
//!   from `cargo run`.
//! - **Windows**: needs an ID of the app. It is in the registry of the user,
//!   so no installer is needed. After the app has quit, a click does nothing:
//!   that would need an installer that registers a COM server.
//! - **Linux**: needs a notification service, which every desktop has. After
//!   the app has quit, a click does nothing.

use std::sync::{Arc, mpsc};
use std::time::Duration;

#[derive(Debug, PartialEq)]
pub struct Message {
    /// It replaces the last one with the same key, where the system can.
    pub key: String,
    pub title: String,
    pub body: String,
}

#[derive(Clone, Debug, PartialEq)]
pub enum Refused {
    /// The user has not allowed it in the system. Only macOS says so.
    #[cfg_attr(not(target_os = "macos"), allow(dead_code))]
    Denied,
    Failed(String),
}

/// The first two methods may wait for a long time, so they are for another
/// thread.
pub trait Sender: Send + Sync + 'static {
    /// Only after the user's click: macOS asks the user then.
    fn allow(&self) -> Result<(), Refused>;
    /// Never asks for a permission. `clicked` is called on another thread.
    fn send(&self, message: &Message, clicked: Box<dyn Fn() + Send + Sync>) -> Result<(), String>;
    /// For the main thread, right before the app ends: there is no event loop,
    /// and a click does nothing. It does not wait much longer than `limit`.
    fn send_within(self: Arc<Self>, message: Message, limit: Duration) -> Result<(), String> {
        let (done, result) = mpsc::channel();
        let send = move || _ = done.send(self.send(&message, Box::new(|| {})));
        std::thread::Builder::new().spawn(send).map_err(|e| e.to_string())?;
        result.recv_timeout(limit).unwrap_or_else(|e| Err(e.to_string()))
    }
}

pub fn system() -> Arc<dyn Sender> {
    Arc::new(imp::System::default())
}

/// For demos. It shows nothing.
pub struct Pretended;

impl Sender for Pretended {
    fn allow(&self) -> Result<(), Refused> {
        Ok(())
    }

    fn send(&self, _: &Message, _: Box<dyn Fn() + Send + Sync>) -> Result<(), String> {
        Ok(())
    }
}

#[cfg(target_os = "macos")]
mod imp {
    use std::future::{Future, poll_fn};
    use std::pin::pin;
    use std::sync::Arc;
    use std::task::Poll;
    use std::time::{Duration, Instant};

    use mac_usernotifications::{Notification, NotificationHandle, block_on, block_on_main, blocking, check_bundle};
    use objc2::MainThreadMarker;

    use super::{Message, Refused, Sender};

    /// With a limit the crate waits for the click. Without one it asks the
    /// system twice a second whether the notification is still there. After
    /// this time it is also old news, and is removed.
    const LIMIT: Duration = Duration::from_secs(24 * 60 * 60);

    #[derive(Default)]
    pub struct System();

    /// Hands the notification to the system from a thread that is not the main
    /// one, and waits for the system to accept it. `send_blocking` of the crate
    /// is not used: it first asks whether the main run loop is idle at this very
    /// moment (`CFRunLoop::is_waiting`) and fails with "Mainthread not running"
    /// when winit is busy drawing. The main loop is pumped by winit all the
    /// time, so there is nothing to check; the answer of the system arrives on
    /// it by itself and wakes this future.
    pub(super) fn deliver(notification: Notification) -> Result<NotificationHandle, String> {
        check_bundle().map_err(|e| e.to_string())?; // without it, the system ends the program
        block_on(notification.send()).map_err(|e| e.to_string())
    }

    impl Sender for System {
        fn allow(&self) -> Result<(), Refused> {
            // Not `block_on_current`: this one never looks at the main loop.
            match blocking::request_auth() {
                Ok(true) => Ok(()),
                Ok(false) => Err(Refused::Denied),
                Err(e) => Err(Refused::Failed(e.to_string())),
            }
        }

        fn send(&self, message: &Message, clicked: Box<dyn Fn() + Send + Sync>) -> Result<(), String> {
            let notification = Notification::new().id(&message.key).title(&message.title).message(&message.body);
            let shown = deliver(notification.timeout(LIMIT))?;
            // It ends at the click, at the limit, or when a new notification
            // with the same key comes.
            std::thread::spawn(move || {
                if block_on(shown.response()).is_ok_and(|r| r.is_default_action()) {
                    clicked();
                }
            });
            Ok(())
        }

        /// The answer of the system comes on the run loop of the main thread,
        /// which nothing else runs then. On another thread the crate refuses
        /// to send. It looks at least once a second, also at the time.
        fn send_within(self: Arc<Self>, message: Message, limit: Duration) -> Result<(), String> {
            MainThreadMarker::new().ok_or("this is not the main thread")?;
            check_bundle().map_err(|e| e.to_string())?;
            let notification = Notification::new().id(&message.key).title(&message.title).message(&message.body);
            let (began, mut sending) = (Instant::now(), pin!(notification.send()));
            let limited = poll_fn(|context| match sending.as_mut().poll(context) {
                Poll::Ready(sent) => Poll::Ready(sent.map(drop).map_err(|e| e.to_string())),
                Poll::Pending if began.elapsed() >= limit => Poll::Ready(Err("the system does not answer".into())),
                Poll::Pending => Poll::Pending,
            });
            block_on_main(limited)
        }
    }
}

#[cfg(windows)]
mod imp {
    use tauri_winrt_notification::Toast;
    use windows_sys::Win32::Foundation::ERROR_SUCCESS;
    use windows_sys::Win32::System::Registry::{HKEY_CURRENT_USER, REG_SZ, RegSetKeyValueW};

    use super::{Message, Refused, Sender};
    use crate::APP_ID;

    #[derive(Default)]
    pub struct System();

    /// Without it, Windows takes the notification and shows nothing.
    fn register() -> Result<(), String> {
        let wide = |text: &str| text.encode_utf16().chain([0]).collect::<Vec<u16>>();
        let key = wide(&format!(r"Software\Classes\AppUserModelId\{APP_ID}"));
        let (name, value) = (wide("DisplayName"), wide("TailSocks"));
        // SAFETY: the texts end with a zero, and the size is that of `value`.
        let result = unsafe {
            RegSetKeyValueW(
                HKEY_CURRENT_USER,
                key.as_ptr(),
                name.as_ptr(),
                REG_SZ,
                value.as_ptr().cast(),
                (value.len() * 2) as u32,
            )
        };
        if result == ERROR_SUCCESS {
            return Ok(());
        }
        Err(std::io::Error::from_raw_os_error(result as i32).to_string())
    }

    impl Sender for System {
        fn allow(&self) -> Result<(), Refused> {
            register().map_err(Refused::Failed)
        }

        fn send(&self, message: &Message, clicked: Box<dyn Fn() + Send + Sync>) -> Result<(), String> {
            register()?;
            let toast = Toast::new(APP_ID).title(&message.title).text1(&message.body);
            let toast = toast.on_activated(move |_| {
                clicked();
                Ok(())
            });
            toast.show().map_err(|e| e.to_string())
        }
    }
}

#[cfg(target_os = "linux")]
mod imp {
    use std::collections::HashMap;
    use std::sync::{Arc, Mutex};

    use zbus::blocking::{Connection, Proxy};
    use zbus::zvariant::Value;

    use super::{Message, Refused, Sender};

    const NAME: &str = "org.freedesktop.Notifications";
    const PATH: &str = "/org/freedesktop/Notifications";

    type Clicked = Box<dyn Fn() + Send + Sync>;

    /// The service sends the clicks to the connection of the notification, so
    /// there is one for all of them.
    struct Service {
        proxy: Proxy<'static>,
        /// The last ID of each key.
        ids: HashMap<String, u32>,
        clicked: Arc<Mutex<HashMap<u32, Clicked>>>,
    }

    #[derive(Default)]
    pub struct System(Mutex<Option<Service>>);

    fn connect() -> zbus::Result<Service> {
        let proxy = Proxy::new(&Connection::session()?, NAME, PATH, NAME)?;
        let clicked = Arc::new(Mutex::new(HashMap::<u32, Clicked>::new()));
        let (signals, all) = (proxy.receive_signal("ActionInvoked")?, clicked.clone());
        std::thread::spawn(move || {
            for signal in signals {
                let Ok((id, _action)) = signal.body().deserialize::<(u32, String)>() else { continue };
                // Other programs' notifications come here too.
                if let Some(clicked) = all.lock().unwrap().get(&id) {
                    clicked();
                }
            }
        });
        Ok(Service { proxy, ids: HashMap::new(), clicked })
    }

    impl System {
        fn with<T>(&self, f: impl FnOnce(&mut Service) -> zbus::Result<T>) -> Result<T, String> {
            let mut service = self.0.lock().unwrap();
            let result = match service.take() {
                Some(s) => Ok(s),
                None => connect(),
            };
            let result = result.and_then(|mut s| f(&mut s).map(|value| (s, value)));
            // After an error the next call connects again.
            let (s, value) = result.map_err(|e| e.to_string())?;
            *service = Some(s);
            Ok(value)
        }
    }

    impl Sender for System {
        fn allow(&self) -> Result<(), Refused> {
            // There is no permission to ask for, but the service may be missing.
            self.with(|s| s.proxy.call::<_, _, (String, String, String, String)>("GetServerInformation", &()))
                .map(drop)
                .map_err(Refused::Failed)
        }

        fn send(&self, message: &Message, clicked: Clicked) -> Result<(), String> {
            self.with(|s| {
                let replaces = s.ids.get(&message.key).copied().unwrap_or(0);
                let actions = ["default", ""]; // a click on the notification itself
                let hints = HashMap::<&str, Value>::new();
                let body = (
                    "TailSocks",
                    replaces,
                    "",
                    message.title.as_str(),
                    message.body.as_str(),
                    &actions[..],
                    hints,
                    -1i32, // the service's own time
                );
                let id: u32 = s.proxy.call("Notify", &body)?;
                let mut all = s.clicked.lock().unwrap();
                all.remove(&replaces);
                all.insert(id, clicked);
                s.ids.insert(message.key.clone(), id);
                Ok(())
            })
        }
    }
}

#[cfg(all(test, target_os = "macos"))]
mod tests {
    use mac_usernotifications::Notification;

    /// A test program has no bundle: the answer must be that reason, not
    /// "Mainthread not running", whatever the main run loop does.
    #[test]
    fn deliver_off_main_thread_reports_the_real_reason() {
        let error = super::imp::deliver(Notification::new().title("t").message("b")).unwrap_err();
        assert!(!error.contains("Mainthread"), "{error}");
        assert!(error.to_lowercase().contains("bundle"), "{error}");
    }
}
