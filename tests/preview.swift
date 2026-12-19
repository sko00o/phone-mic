// Render the actual SwiftUI panel offscreen, with inert documentation data.
// GUIDE_TEST removes receiver startup and teardown from the view lifecycle.
import AppKit
import SwiftUI

@main struct Preview {
    @MainActor static func render<V: View>(_ view: V, name: String) throws {
        let host = NSHostingView(rootView: view.environment(\.colorScheme, .dark))
        let size = host.fittingSize
        let frame = NSRect(origin: .zero, size: size)
        let window = NSWindow(contentRect: frame, styleMask: .borderless, backing: .buffered, defer: false)
        window.appearance = NSAppearance(named: .darkAqua)
        window.contentView = host
        window.layoutIfNeeded()
        host.displayIfNeeded()
        let rep = NSBitmapImageRep(bitmapDataPlanes: nil,
            pixelsWide: Int(ceil(size.width * 2)), pixelsHigh: Int(ceil(size.height * 2)),
            bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
            colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
        rep.size = size
        host.cacheDisplay(in: host.bounds, to: rep)
        let data = rep.representation(using: .png, properties: [:])!
        try data.write(to: URL(fileURLWithPath: ".cache/preview-\(name).png"))
        print(name, size)
    }

    @MainActor static func main() throws {
        _ = NSApplication.shared
        let r = Receiver()
        r.address = "192.0.2.8"
        r.interfaces = [Endpoint(IP: r.address, Interface: "en1")]
        r.current.URL = "https://192.0.2.8:47831/"
        r.current.PIN = "00000000"
        r.qr = qrImage("https://example.invalid/phone-mic-demo")
        r.current.Driver = true
        r.installed = true
        r.usage = 0
        try render(Panel(receiver:r), name:"idle")
        r.current.Client = ui("手机浏览器", "Mobile browser")
        r.current.Active = true
        r.current.Routing = true
        r.current.Default = true
        r.current.Frames = 48000
        r.usage = 1
        r.peak = 0.68
        try render(Panel(receiver:r), name:"live")
        r.current.Muted = true
        r.peak = 0
        try render(Panel(receiver:r), name:"muted")
        try render(AccessGuide(), name:"guide")
    }
}
