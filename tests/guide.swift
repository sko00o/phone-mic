import AppKit
import CoreImage
import Foundation
@main struct GuideTest {
    // Render the same QR at the logical window size and Retina size.
    // A scanner needs the complete URL fragment to authenticate a phone.
    @MainActor static func checkQR(){
        let sample="https://192.0.2.24:47831/#" + String(repeating: "z", count: 32)
        guard let code=qrImage(sample),
              let detector=CIDetector(ofType:CIDetectorTypeQRCode,context:nil,options:[CIDetectorAccuracy:CIDetectorAccuracyHigh]) else { fatalError("QR generation or detection unavailable") }
        for scale in [1,2] {
            let width=220*scale
            let rep=NSBitmapImageRep(bitmapDataPlanes:nil,pixelsWide:width,pixelsHigh:width,
                bitsPerSample:8,samplesPerPixel:4,hasAlpha:true,isPlanar:false,
                colorSpaceName:.deviceRGB,bytesPerRow:0,bitsPerPixel:0)!
            NSGraphicsContext.saveGraphicsState()
            let screen=NSGraphicsContext(bitmapImageRep:rep)!
            NSGraphicsContext.current=screen
            screen.imageInterpolation = .none
            let frame=NSRect(x:0,y:0,width:width,height:width)
            NSColor.white.setFill()
            frame.fill()
            let pad=CGFloat(18*scale)
            code.draw(in:frame.insetBy(dx:pad,dy:pad),from:.zero,operation:.sourceOver,fraction:1.0)
            NSGraphicsContext.restoreGraphicsState()
            let feature=detector.features(in:CIImage(cgImage:rep.cgImage!)).first as? CIQRCodeFeature
            precondition(feature?.messageString==sample, "The complete pairing URL must survive QR rendering")
        }
        print("PASS: QR scan round-trip at 1x and 2x.")
    }
    @MainActor static func main(){
        checkQR()
        let good = URL(fileURLWithPath:"/System/Applications/QuickTime Player.app",isDirectory:true)
        guard let client=MicClient(good) else { fatalError("Expected a system app") }
        precondition(client.name=="QuickTime Player")
        precondition(MicClient(URL(fileURLWithPath:"/Applications"))==nil)
        precondition(MicClient(URL(fileURLWithPath:"/tmp/nonexistent.app"))==nil)
        precondition(MicClient(URL(string:"https://example.invalid/not-an-app.app")!)==nil)
        let pb=NSPasteboard.withUniqueName()
        defer { pb.releaseGlobally() }
        precondition(pb.writeObjects([client.fileReference]))
        precondition(pb.types?.contains(.fileURL)==true)
        let ref=pb.readObjects(forClasses:[NSURL.self],options:[.urlReadingFileURLsOnly:true])?.first as? URL
        precondition(ref?.standardizedFileURL.path==client.url.path)
        print("PASS: app selection, invalid files, application URL drag pasteboard round-trip.")
    }
}
