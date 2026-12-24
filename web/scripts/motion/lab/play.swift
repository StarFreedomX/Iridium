// The window play.mjs plays a tape in on a Mac: off the screen, in no Dock, taking no focus.
//   swiftc -O play.swift -o play; ./play <url> <width> <height>
import AppKit
import WebKit
let a = CommandLine.arguments, size = NSRect(x: 0, y: 0, width: Double(a[2])!, height: Double(a[3])!)
let app = NSApplication.shared
app.setActivationPolicy(.prohibited)
let w = NSWindow(contentRect: size.offsetBy(dx: -6000, dy: 0), styleMask: .borderless, backing: .buffered, defer: false)
let conf = WKWebViewConfiguration()
conf.websiteDataStore = .nonPersistent()
let v = WKWebView(frame: size, configuration: conf)
v.setValue(false, forKey: "windowOcclusionDetectionEnabled")
w.contentView = v
w.orderFrontRegardless()
v.load(URLRequest(url: URL(string: a[1])!))
// Whose processor time play.mjs reads.
DispatchQueue.main.asyncAfter(deadline: .now() + 2) { print(v.value(forKey: "_webProcessIdentifier") ?? 0); fflush(stdout) }
app.run()
