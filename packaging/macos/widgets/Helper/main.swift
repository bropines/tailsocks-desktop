// tailsocks-widgets reload: asks macOS to draw the widgets of TailSocks again.
// Only Swift can, so the app runs this after its state has changed, see
// crates/tailsocks-app/src/widgets/reload.rs. It lies in Contents/MacOS, so
// its bundle is the app's, whose widgets these are.

import Foundation
import WidgetKit

guard CommandLine.arguments.dropFirst() == ["reload"] else {
    FileHandle.standardError.write("usage: tailsocks-widgets reload\n".data(using: .utf8)!)
    exit(2)
}
WidgetCenter.shared.reloadAllTimelines()
// The request goes to macOS in the background. Exiting at once could lose it.
RunLoop.main.run(until: Date().addingTimeInterval(0.5))
