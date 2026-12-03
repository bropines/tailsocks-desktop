//! What a system gets that asks for it only after its window was opened, as
//! Windows does. Apart from the system, so that it has tests everywhere.

use std::cell::{Cell, RefCell};
use std::sync::{Arc, Mutex, MutexGuard, PoisonError};

use super::Offer;

struct Pending {
    number: u64,
    offer: Arc<Offer>,
    asked: bool,
}

/// The offer of the newest click. All handlers read it when they are called,
/// so also one that could not be removed never offers something older.
#[derive(Clone, Default)]
pub struct Slot(Arc<Mutex<Option<Pending>>>);

impl Slot {
    /// A panic must not go through the system that calls this.
    fn lock(&self) -> MutexGuard<'_, Option<Pending>> {
        self.0.lock().unwrap_or_else(PoisonError::into_inner)
    }

    /// For the handler. `None` is after an error: then there is nothing.
    pub fn ask(&self) -> Option<Arc<Offer>> {
        let mut slot = self.lock();
        let pending = slot.as_mut()?;
        pending.asked = true;
        Some(pending.offer.clone())
    }

    /// The offer with this number, if it is still the newest one and nobody
    /// has asked for it.
    pub fn unasked(&self, number: u64) -> Option<Arc<Offer>> {
        self.lock().as_ref().filter(|p| p.number == number && !p.asked).map(|p| p.offer.clone())
    }
}

/// What belongs to one window.
pub trait Manager: Clone {
    type Token;

    /// Adds a handler that asks the slot.
    fn add(&self, slot: &Slot) -> Result<Self::Token, String>;

    /// It may fail, for example because the window is gone. See [`Slot`].
    fn remove(&self, token: Self::Token);

    /// May run the message loop, so also another click, before it returns.
    fn show(&self) -> Result<(), String>;
}

pub struct Offers<M: Manager> {
    pub slot: Slot,
    last: RefCell<Option<(M, M::Token)>>,
    count: Cell<u64>,
}

impl<M: Manager> Default for Offers<M> {
    fn default() -> Self {
        Offers { slot: Slot::default(), last: RefCell::new(None), count: Cell::new(0) }
    }
}

impl<M: Manager> Offers<M> {
    /// Opens the system's window. Returns the offer's number. After an error
    /// the offer is gone. Nothing may be borrowed or locked during the calls.
    pub fn show(&self, manager: M, offer: Arc<Offer>) -> Result<u64, String> {
        let number = self.count.get() + 1;
        self.count.set(number);
        *self.slot.lock() = None;
        let last = self.last.take();
        if let Some((old, token)) = last {
            old.remove(token);
        }
        let token = manager.add(&self.slot)?;
        drop(self.last.replace(Some((manager.clone(), token))));
        *self.slot.lock() = Some(Pending { number, offer, asked: false });
        if let Err(why) = manager.show() {
            let mut slot = self.slot.lock();
            if slot.as_ref().is_some_and(|p| p.number == number) {
                *slot = None;
            }
            return Err(why);
        }
        Ok(number)
    }
}

#[cfg(test)]
mod tests {
    use std::rc::Rc;

    use super::super::Item;
    use super::*;

    type During = Option<Box<dyn FnOnce()>>;

    #[derive(Clone, Default)]
    struct Window {
        handlers: Rc<RefCell<Vec<(u32, Slot)>>>,
        next: Rc<Cell<u32>>,
        /// `remove` does not work.
        stuck: bool,
        add_fails: bool,
        show_fails: bool,
        during_show: Rc<RefCell<During>>,
    }

    impl Manager for Window {
        type Token = u32;

        fn add(&self, slot: &Slot) -> Result<u32, String> {
            if self.add_fails {
                return Err("add".into());
            }
            let token = self.next.replace(self.next.get() + 1);
            self.handlers.borrow_mut().push((token, slot.clone()));
            Ok(token)
        }

        fn remove(&self, token: u32) {
            if !self.stuck {
                self.handlers.borrow_mut().retain(|(t, _)| *t != token);
            }
        }

        fn show(&self) -> Result<(), String> {
            let during = self.during_show.take();
            if let Some(during) = during {
                during();
            }
            if self.show_fails { Err("show".into()) } else { Ok(()) }
        }
    }

    impl Window {
        /// What each handler offers.
        fn ask(&self) -> Vec<Item> {
            self.handlers.borrow().iter().filter_map(|(_, slot)| slot.ask()).map(|o| o.item.clone()).collect()
        }
    }

    fn item(n: u8) -> Item {
        Item::Address([100, 64, 0, n].into())
    }

    fn offer(n: u8) -> Arc<Offer> {
        Arc::new(Offer { item: item(n), title: "IP address".into(), failure: "no".into(), report: Arc::new(|_| {}) })
    }

    #[test]
    fn the_newest_click_counts() {
        let (offers, window) = (Offers::default(), Window::default());
        offers.show(window.clone(), offer(1)).unwrap();
        offers.show(window.clone(), offer(2)).unwrap();
        assert_eq!(window.ask(), [item(2)], "one handler, and not the first offer");
        assert_eq!(window.ask(), [item(2)], "Windows may ask again");
    }

    #[test]
    fn a_handler_that_stays_never_offers_something_older() {
        let stuck = Window { stuck: true, ..Window::default() };
        let (offers, new) = (Offers::default(), Window::default());
        offers.show(stuck.clone(), offer(1)).unwrap();
        offers.show(new.clone(), offer(2)).unwrap();
        assert_eq!((stuck.ask(), new.ask()), (vec![item(2)], vec![item(2)]));
    }

    #[test]
    fn nothing_is_offered_after_an_error() {
        let (offers, good) = (Offers::default(), Window { stuck: true, ..Window::default() });
        for (add_fails, show_fails, why) in [(true, false, "add"), (false, true, "show")] {
            offers.show(good.clone(), offer(1)).unwrap();
            let bad = Window { add_fails, show_fails, ..Window::default() };
            assert_eq!(offers.show(bad.clone(), offer(2)), Err(why.into()));
            assert!(good.ask().is_empty() && bad.ask().is_empty(), "{why}");
        }
    }

    /// The second click comes while the window for the first one opens.
    #[test]
    fn a_late_error_of_the_first_click_keeps_the_second_offer() {
        let (offers, second) = (Rc::new(Offers::default()), Window::default());
        let first = Window { show_fails: true, ..Window::default() };
        let (inner, window) = (offers.clone(), second.clone());
        let during = move || assert_eq!(inner.show(window, offer(2)), Ok(2));
        first.during_show.replace(Some(Box::new(during)));
        assert!(offers.show(first.clone(), offer(1)).is_err());
        assert_eq!((first.ask(), second.ask()), (vec![], vec![item(2)]));
    }

    #[test]
    fn knows_if_nobody_asked() {
        let (offers, window) = (Offers::default(), Window::default());
        let first = offers.show(window.clone(), offer(1)).unwrap();
        assert!(offers.slot.unasked(first).is_some());
        let second = offers.show(window.clone(), offer(2)).unwrap();
        assert!(offers.slot.unasked(first).is_none(), "it is not the newest one any more");
        assert!(offers.slot.unasked(second).is_some());
        window.ask();
        assert!(offers.slot.unasked(second).is_none());
    }
}
