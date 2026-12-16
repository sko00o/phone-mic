import AppKit
let dst = URL(fileURLWithPath:CommandLine.arguments[1])
for base in [16,32,128,256,512] {
    for scale in [1,2] {
        let n = base * scale
        let bitmap = NSBitmapImageRep(bitmapDataPlanes:nil,pixelsWide:n,pixelsHigh:n,bitsPerSample:8,samplesPerPixel:4,hasAlpha:true,isPlanar:false,colorSpaceName:.deviceRGB,bytesPerRow:0,bitsPerPixel:0)!
        NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep:bitmap)!
        let ctx = NSGraphicsContext.current!.cgContext
        ctx.scaleBy(x:CGFloat(n)/1024,y:CGFloat(n)/1024)
        let b = NSBezierPath(roundedRect:NSRect(x:72,y:72,width:880,height:880),xRadius:209,yRadius:209)
        NSGradient(starting:NSColor(srgbRed:0.10,green:0.31,blue:0.32,alpha:1),ending:NSColor(srgbRed:0.02,green:0.10,blue:0.14,alpha:1))!.draw(in:b,angle:-64)
        NSColor(srgbRed:0.53,green:0.98,blue:0.78,alpha:1).setFill()
        for (i,height) in [112,238,368,238,112].enumerated() {
            NSBezierPath(roundedRect:NSRect(x:CGFloat(292+i*96),y:CGFloat(578-height/2),width:56,height:CGFloat(height)),xRadius:28,yRadius:28).fill()
        }
        NSColor.white.setStroke()
        let m = NSBezierPath()
        m.lineWidth=49; m.lineCapStyle = .round
        m.appendArc(withCenter:NSPoint(x:512,y:535),radius:245,startAngle:201,endAngle:339)
        m.move(to:NSPoint(x:512,y:290)); m.line(to:NSPoint(x:512,y:204))
        m.stroke()
        let name = "icon_\(base)x\(base)" + (scale == 2 ? "@2x" : "") + ".png"
        try bitmap.representation(using:.png,properties:[:])!.write(to:dst.appendingPathComponent(name))
    }
}
