//! Moving settings to another computer, or back, in a file without secrets.
//!
//! [`fields`] is the list of what a file may have, and nothing else is ever
//! written or used. So there are no keys, passwords, ports, devices or control
//! servers in it. [`file`] reads and writes it, [`plan`] says what would
//! change, and [`apply`] changes it with the same calls as the settings page.

pub mod apply;
pub mod copy;
pub mod fields;
pub mod file;
pub mod plan;

#[cfg(test)]
pub mod testing;
