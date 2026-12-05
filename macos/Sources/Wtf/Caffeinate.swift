import AppKit
import IOKit.pwr_mgt

/// Keep awake, like `caffeinate -d`: while on, the display doesn't sleep
/// when idle, and so neither does the Mac. App-wide (every window's button
/// shows it) and not saved: it's off at each launch, and quitting ends it.
@MainActor
enum Caffeinate {
    static let changed = Notification.Name("wtfCaffeinateChanged")
    private static var assertion: IOPMAssertionID = 0
    static private(set) var on = false

    /// Turns it on or off; false if macOS refused.
    @discardableResult
    static func set(_ want: Bool) -> Bool {
        guard want != on else { return true }
        if want {
            var id: IOPMAssertionID = 0
            let r = IOPMAssertionCreateWithName(kIOPMAssertionTypePreventUserIdleDisplaySleep as CFString,
                                                IOPMAssertionLevel(kIOPMAssertionLevelOn),
                                                "wtf: Keep Awake is on" as CFString, &id)
            guard r == kIOReturnSuccess else { return false }
            assertion = id
        } else {
            IOPMAssertionRelease(assertion)
            assertion = 0
        }
        on = want
        NotificationCenter.default.post(name: changed, object: nil)
        return true
    }
}
