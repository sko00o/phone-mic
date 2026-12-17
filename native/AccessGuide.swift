import SwiftUI
import AppKit
import UniformTypeIdentifiers

/// App selection is local to the guide. It never changes the audio route.
struct MicClient: Equatable {
    let url: URL
    let name: String
    init?(_ file: URL) {
        guard file.isFileURL else { return nil }
        let item = file.standardizedFileURL.resolvingSymlinksInPath()
        guard item.pathExtension.lowercased() == "app",
              let app = Bundle(url: item),
              app.object(forInfoDictionaryKey: "CFBundlePackageType") as? String == "APPL",
              let binary = app.executableURL, FileManager.default.isExecutableFile(atPath: binary.path)
        else { return nil }
        url = item
        name = item.deletingPathExtension().lastPathComponent
    }

    // Export the real file reference for macOS drop targets, not a string or a copy.
    var fileReference: NSURL { url as NSURL }
}

enum AccessPage: CaseIterable, Identifiable {
    case microphone
    case drag
    var label: String { self == .microphone ? ui("麦克风", "Microphone") : ui("手动添加", "Manual addition") }
    var id: Self { self }
}

enum SystemPage: String {
    case mic = "com.apple.preference.security?Privacy_Microphone"
    case privacy = "com.apple.settings.PrivacySecurity.extension?Privacy"
    case sound = "com.apple.preference.sound?input"
    @MainActor func open() -> Bool {
        guard let url = URL(string:"x-apple.systempreferences:" + rawValue) else { return false }
        return NSWorkspace.shared.open(url)
    }
}

/// A native drop surface makes Finder file references available even when
/// System Settings is the active app. A drop never launches or authorizes an app.
final class AppDropView: NSView, NSDraggingSource {
    var selected: MicClient?
    var onDropFile: (URL?) -> Void = { _ in }
    var onHighlight: (Bool) -> Void = { _ in }
    var onChoose: () -> Void = {}
    private var down: NSPoint?
    override init(frame frameRect: NSRect) {
        super.init(frame: frameRect)
        registerForDraggedTypes([.fileURL])
        setAccessibilityElement(true)
        setAccessibilityRole(.button)
    }
    required init?(coder: NSCoder) { nil }
    override func acceptsFirstMouse(for event: NSEvent?) -> Bool { true }
    override var mouseDownCanMoveWindow: Bool { false }
    override func resetCursorRects() {
        addCursorRect(bounds, cursor: selected == nil ? .pointingHand : .openHand)
    }
    override func accessibilityPerformPress() -> Bool { onChoose(); return true }
    override func mouseDown(with event: NSEvent) { down = event.locationInWindow }
    override func mouseUp(with event: NSEvent) {
        defer { down = nil }
        if down != nil && bounds.contains(convert(event.locationInWindow, from: nil)) { onChoose() }
    }
    override func mouseDragged(with event: NSEvent) {
        guard let client=selected, let origin=down, FileManager.default.fileExists(atPath:client.url.path) else { return }
        let here = event.locationInWindow
        guard hypot(here.x-origin.x,here.y-origin.y)>4 else { return }
        down=nil
        let item=NSDraggingItem(pasteboardWriter:client.fileReference)
        let image=NSWorkspace.shared.icon(forFile:client.url.path)
        let point=convert(here, from:nil)
        item.setDraggingFrame(NSRect(x:point.x-30,y:point.y-30,width:60,height:60), contents:image)
        beginDraggingSession(with:[item],event:event,source:self)
    }
    func draggingSession(_ session: NSDraggingSession, sourceOperationMaskFor context: NSDraggingContext) -> NSDragOperation {
        // Never allow the receiving app to move or delete the original.
        [.copy,.link,.generic]
    }
    private func readURL(_ sender: NSDraggingInfo) -> URL? {
        let items=sender.draggingPasteboard.readObjects(forClasses:[NSURL.self],options:[.urlReadingFileURLsOnly:true])
        guard let items, items.count==1 else { return nil }
        return items.first as? URL
    }
    override func draggingEntered(_ sender:NSDraggingInfo) -> NSDragOperation {
        guard (sender.draggingSource as? AppDropView) !== self, readURL(sender) != nil else { return [] }
        onHighlight(true)
        return .copy
    }
    override func draggingExited(_ sender:NSDraggingInfo?) { onHighlight(false) }
    override func performDragOperation(_ sender:NSDraggingInfo) -> Bool {
        onHighlight(false)
        let url=readURL(sender)
        onDropFile(url)
        return url.flatMap(MicClient.init) != nil
    }
}
struct DropOverlay:NSViewRepresentable {
    let client:MicClient?
    let accept:(URL?) -> Void
    let highlight:(Bool) -> Void
    let choose:() -> Void
    func makeNSView(context:Context)->AppDropView{AppDropView(frame:.zero)}
    func updateNSView(_ view:AppDropView,context:Context){
        view.selected=client;view.onDropFile=accept;view.onHighlight=highlight;view.onChoose=choose
        view.setAccessibilityLabel(client.map{ui("拖动 \($0.name).app 或点按更换应用", "Drag \($0.name).app or click to change apps")} ?? ui("选择需要使用麦克风的应用，也可从访达拖入", "Choose a microphone app or drop one from Finder"))
        view.window?.invalidateCursorRects(for:view)
    }
}

@MainActor final class GuideWindow:NSObject,NSWindowDelegate {
    static let shared=GuideWindow()
    private var panel:NSPanel?
    func show(){
        if let panel {
            panel.makeKeyAndOrderFront(nil)
            return
        }
        let parent=NSApp.keyWindow
        let content=NSHostingController(rootView:AccessGuide())
        let p=NSPanel(contentRect:NSRect(x:0,y:0,width:410,height:560),
                      styleMask:[.titled,.closable,.utilityWindow,.fullSizeContentView],
                      backing:.buffered,defer:false)
        p.title=ui("Phone Mic · 接入其他 App", "Phone Mic · Connect an app")
        p.titleVisibility = .hidden
        p.titlebarAppearsTransparent=true
        p.isReleasedWhenClosed=false
        p.isFloatingPanel=true
        p.level = .floating
        p.hidesOnDeactivate=false
        p.isMovableByWindowBackground=true
        p.contentViewController=content
        p.setContentSize(content.view.fittingSize)
        p.delegate=self
        p.appearance=NSAppearance(named:.darkAqua)
        if let frame=(parent?.screen ?? NSScreen.main)?.visibleFrame {
            let x=max(frame.minX,frame.maxX-p.frame.width-18)
            let y=max(frame.minY,frame.midY-p.frame.height/2)
            p.setFrameOrigin(NSPoint(x:x,y:y))
        } else { p.center() }
        panel=p
        p.makeKeyAndOrderFront(nil)
    }
    func close(){panel?.close()}
    func windowWillClose(_ notification: Notification){panel=nil}
}

struct AccessGuide:View {
    @State private var page=AccessPage.microphone
    @State private var client:MicClient?
    @State private var hover=false
    @State private var message=""
    @State private var copied=false
    private var targetLabel:String{
        guard let name=client?.name else{return ui("需要收音的 App", "your app")}
        return ui("「", "“") + String(name.prefix(22)) + (name.count>22 ? "…" : "") + ui("」", "”")
    }
    private func accept(_ url:URL?){
        guard let url, let app=MicClient(url) else {message=ui("请选择一个有效的 .app 应用程序。", "Choose a valid .app bundle.");return}
        guard Bundle(url:app.url)?.bundleIdentifier != Bundle.main.bundleIdentifier else{
            message=ui("Phone Mic 负责接收手机声音。请选择需要录音或通话的 App。", "Select the app you use for calls or recording.");return
        }
        message="";copied=false;client=app
    }
    private func choose(){
        let panel=NSOpenPanel()
        panel.title=ui("选择需要收音的 App", "Choose an app")
        panel.message=ui("仅用于显示授权步骤，不会自动启动或授权。", "This only displays instructions. It never launches the app or grants access.")
        panel.allowedContentTypes=[.applicationBundle]
        panel.directoryURL=URL(fileURLWithPath:"/Applications",isDirectory:true)
        panel.canChooseDirectories=false
        panel.allowsMultipleSelection=false
        panel.prompt=ui("选择", "Choose")
        if panel.runModal() == .OK { accept(panel.url) }
    }
    private func show(_ destination:SystemPage){
        message=destination.open() ? "" : ui("请手动打开「系统设置 → 隐私与安全性」。", "Open System Settings → Privacy & Security.")
    }
    private func copyPath(){
        guard let client else{return}
        let board=NSPasteboard.general
        board.clearContents()
        copied=board.setString(client.url.path,forType:.string)
        DispatchQueue.main.asyncAfter(deadline:.now()+2){copied=false}
    }
    var body:some View{
        VStack(alignment:.leading,spacing:16){
            HStack(spacing:9){
                Image(systemName:"mic.badge.plus").foregroundStyle(mintInk)
                Text(ui("接入其他 App", "Connect an app")).font(.system(size:21,weight:.semibold))
                Spacer()
                Label(ui("置顶", "On top"),systemImage:"pin.fill").font(.caption).foregroundStyle(dim)
            }
            Text(ui("Phone Mic 提供虚拟输入。请给实际收音的 App 授予麦克风权限。", "Allow microphone access for the app that will use Phone Mic."))
                .foregroundStyle(dim).lineSpacing(3).fixedSize(horizontal:false,vertical:true)
            VStack(spacing:10){
                HStack(spacing:13){
                    if let client {
                        Image(nsImage:NSWorkspace.shared.icon(forFile:client.url.path)).resizable().interpolation(.high).frame(width:52,height:52)
                        VStack(alignment:.leading,spacing:5){
                            Text(client.name).font(.headline).lineLimit(1).truncationMode(.middle)
                            Text(client.url.path).font(.system(size:11)).foregroundStyle(dim).lineLimit(2).truncationMode(.middle)
                        }
                    } else {
                        Image(systemName:"square.and.arrow.down").font(.system(size:28)).foregroundStyle(mintInk).frame(width:48)
                        VStack(alignment:.leading,spacing:5){
                            Text(ui("从访达拖入一个 App", "Drop an app from Finder")).font(.system(size:15,weight:.medium))
                            Text(ui("也可以点击这里选择应用", "Or click here to choose one")).foregroundStyle(dim).font(.callout)
                        }
                    }
                    Spacer(minLength:0)
                    Image(systemName:client==nil ? "plus.circle" : "arrow.up.left.and.arrow.down.right").foregroundStyle(mintInk)
                }.padding(.horizontal,14).frame(height:81)
                .background(mintInk.opacity(hover ? 0.18 : 0.05),in:RoundedRectangle(cornerRadius:14))
                .overlay(RoundedRectangle(cornerRadius:14).stroke(mintInk.opacity(hover ? 1 : 0.52),style:StrokeStyle(lineWidth:1.2,dash:[5,4])))
                .overlay(DropOverlay(client:client,accept:accept,highlight:{hover=$0},choose:choose))
                .help(client==nil ? ui("从访达拖入 .app 文件", "Drop an .app from Finder") : ui("按住图标拖出应用，或点按更换", "Drag the icon out or click to change apps"))
                HStack(spacing:14){
                    Button(client==nil ? ui("选择 App…", "Choose…") : ui("更换 App…", "Change…"),action:choose)
                    Spacer()
                    Button(ui("在访达显示", "Show in Finder")){if let client{NSWorkspace.shared.activateFileViewerSelecting([client.url])}}.disabled(client==nil).opacity(client==nil ? 0.40 : 1)
                    Button(copied ? ui("已复制", "Copied") : ui("复制路径", "Copy path"),action:copyPath).disabled(client==nil).opacity(client==nil ? 0.40 : 1)
                }.buttonStyle(.link).foregroundStyle(mintInk).font(.system(size:12))
            }
            if !message.isEmpty{ Text(message).foregroundStyle(amber).font(.callout).fixedSize(horizontal:false,vertical:true) }
            Picker(ui("权限类型", "Permission"),selection:$page){
                ForEach(AccessPage.allCases){item in Text(item.label).tag(item)}
            }.labelsHidden().pickerStyle(.segmented)
            if page == .microphone{
                Step(n:"1",title:ui("在目标 App 中开始录音或通话", "Start a recording or call in the app"),subtitle:ui("首次使用时，核对弹窗中的应用名，再点击「允许」。如果使用网页，还要允许网站访问麦克风。", "Check the app name and choose Allow. For a website, also allow the mic in your browser."))
                Step(n:"2",title:ui("检查麦克风开关", "Check microphone access"),subtitle:ui("在列表中找到\(targetLabel)。打开开关后，回到应用，将音频输入选为 Phone Mic。", "Enable \(targetLabel) in the list. Back in the app, select Phone Mic as the input."))
                Text(ui("麦克风页不支持手动拖入。如果列表为空，先让应用请求收音。仍无弹窗时，请检查系统隐私限制。", "The mic list only shows apps that have requested access. If no prompt appears, check privacy restrictions.")).foregroundStyle(amber).font(.callout).lineSpacing(3).fixedSize(horizontal:false,vertical:true)
            }else{
                Step(n:"1",title:ui("找到支持添加的权限页", "Find a list that allows adding apps"),subtitle:ui("在「隐私与安全性」中选择应用明确需要的权限。若仍在上次打开的子页，点左上角返回。", "In Privacy & Security, choose a permission the app explicitly needs. Go back if a subpage is open."))
                Step(n:"2",title:ui("拖动上方 App 图标到权限列表", "Drag the app icon into the list"),subtitle:ui("若无法拖入，先点上方「复制路径」，再点系统列表的「＋」，按 ⇧⌘G 粘贴并核对路径。", "If drag is unavailable, copy the path, click + and press ⇧⌘G. Paste and verify the path."))
                Text(ui("添加 App 不代表授权成功。由你在系统中确认。使用 Phone Mic 收音无需授予辅助功能、录屏或完全磁盘访问权限。", "Confirm changes in Settings. Phone Mic needs no Accessibility, Screen Recording or Full Disk Access.")).foregroundStyle(amber).font(.callout).lineSpacing(3).fixedSize(horizontal:false,vertical:true)
            }
            Spacer(minLength:0)
            HStack {
                Button(ui("完成", "Done")){GuideWindow.shared.close()}.keyboardShortcut(.cancelAction)
                Spacer()
                Button(page == .microphone ? ui("打开麦克风设置", "Open Microphone settings") : ui("打开隐私与安全性", "Open Privacy & Security")){
                    show(page == .microphone ? .mic : .privacy)
                }.buttonStyle(.borderedProminent).tint(Color(red:0.11,green:0.48,blue:0.40)).controlSize(.large)
            }
        }.padding(.horizontal,22).padding(.top,35).padding(.bottom,19)
            .frame(width:405,height:594,alignment:.topLeading)
            .background(LinearGradient(colors:[Color(red:0.07,green:0.19,blue:0.2),Color(red:0.04,green:0.10,blue:0.13)],startPoint:.topLeading,endPoint:.bottomTrailing).ignoresSafeArea())
            .preferredColorScheme(.dark)
    }
}
