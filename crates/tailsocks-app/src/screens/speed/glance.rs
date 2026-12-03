//! The speed and the history in a tile of the home page. They are measured and
//! asked for like on their page, and only while their tile can be seen.

use std::collections::HashMap;

use eframe::egui::{Painter, Rect, Ui};

use super::draw::{self, Piece};
use super::history::History;
use super::meter::Meter;
use super::timeline::Stretch;
use crate::design::{Tokens, Tone};
use crate::ui::Cx;

#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash)]
pub enum About {
    Speed,
    History,
}

/// What is drawn under the texts of the tile, which say the same.
#[derive(Clone, Debug, PartialEq)]
pub enum Drawing {
    None,
    /// The last minute, and the top of its scale.
    Graph(Vec<Piece>, f64),
    Bar(Vec<Stretch>),
}

impl Drawing {
    pub fn paint(&self, painter: &Painter, t: &Tokens, rect: Rect) {
        match self {
            Drawing::None => {}
            Drawing::Graph(pieces, top) => draw::small_graph(painter, t, rect, (pieces, *top)),
            Drawing::Bar(stretches) => draw::small_bar(painter, t, rect, stretches),
        }
    }
}

#[derive(Clone, Debug, PartialEq)]
pub struct Glance {
    pub tone: Tone,
    pub value: String,
    pub detail: String,
    /// Why the last question failed, for the tooltip.
    pub reason: String,
    pub drawing: Drawing,
}

/// What a tile is about, and the ID of its account.
pub type Key = (About, String);

/// Of all tiles.
#[derive(Default)]
pub struct Glances {
    meters: HashMap<String, Meter>,
    histories: HashMap<String, History>,
    /// Only of the tiles that can be seen now.
    shown: HashMap<Key, Glance>,
}

impl Glances {
    /// Call it once in each frame, with the tiles that can be seen. The others
    /// ask nothing, and what they said before is not shown again.
    pub fn update(&mut self, ui: &Ui, cx: &Cx, seen: &[Key]) {
        let accounts = &cx.view.snapshot.accounts;
        let exists = |id: &String| accounts.iter().any(|account| account.id == *id);
        self.meters.retain(|id, _| exists(id));
        self.histories.retain(|id, _| exists(id));
        self.shown.clear();
        for key in seen {
            let (about, id) = key;
            let Some(account) = accounts.iter().find(|account| account.id == *id) else { continue };
            let glance = match about {
                About::Speed => self.meters.entry(id.clone()).or_default().glance(ui, cx, account),
                About::History => self.histories.entry(id.clone()).or_default().glance(ui, cx, account),
            };
            self.shown.insert(key.clone(), glance);
        }
    }

    pub fn get(&self, about: About, account: &str) -> Option<&Glance> {
        self.shown.get(&(about, account.to_owned()))
    }
}
