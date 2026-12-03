// The texts come from i18n/*/widget.ftl, see scripts/widget-strings.py.

import Foundation

/// A text of Localizable.xcstrings, with its variables, which are %@ there.
func L(_ key: String, _ args: CVarArg...) -> String {
    let format = Bundle.main.localizedString(forKey: key, value: nil, table: nil)
    return args.isEmpty ? format : String(format: format, arguments: args)
}
