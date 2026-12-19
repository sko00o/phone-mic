import SwiftUI
import AppKit
import CoreImage
import CoreImage.CIFilterBuiltins

private let usesChinese = Locale.preferredLanguages.first?.lowercased().hasPrefix("zh") == true
func ui(_ zh: String, _ en: String) -> String { usesChinese ? zh : en }

struct Endpoint: Decodable, Hashable {
    var IP, Interface: String
    var label: String { (Interface == "en0" ? ui("以太网", "Ethernet") : Interface == "en1" ? "Wi-Fi" : Interface) + "  ·  " + IP }
}
struct Snapshot: Decodable {
    var URL="", PIN="", Leaf="", Root="", CertPath="", Client="", Error=""
    var Driver=false, Active=false, Default=false, Routing=false, Muted=false
    var Level=0.0
    var Frames=0, Played=0, AudioError=0
}
func decode<T:Decodable>(_ data:UnsafeMutablePointer<CChar>?) -> T? {
    guard let data else{return nil}
    defer{free(data)}
    return try? JSONDecoder().decode(T.self,from:Data(bytes:data,count:strlen(data)))
}
func qrImage(_ value:String) -> NSImage? {
    guard !value.isEmpty else{return nil}
    let filter=CIFilter.qrCodeGenerator()
    filter.message=Data(value.utf8)
    filter.correctionLevel="M"
    guard let matrix=filter.outputImage else{return nil}
    let large=matrix.transformed(by:CGAffineTransform(scaleX:12,y:12))
    guard let result=CIContext().createCGImage(large,from:large.extent) else{return nil}
    return NSImage(cgImage:result,size:large.extent.size)
}
struct ReleaseView: Decodable {
    var Text=ui("检查更新","Check updates"), Hint=""
    var Disabled=false, Offer=false, Done=false, Recover=false
}
@MainActor final class Receiver:ObservableObject {
    @Published var release=ReleaseView()
    func updateAction(){
        PMCheckOrInstall()
        releaseStatus()
    }
    func releaseStatus(){
        guard let info:ReleaseView=decode(PMUpdateStatus(usesChinese ? 1:0)) else{return}
        if info.Done{ NSApp.terminate(nil);return }
        if info.Recover{start()}
        release=info
    }
    @Published var current=Snapshot()
    @Published var interfaces:[Endpoint]=[]
    @Published var address=""
    @Published var qr:NSImage?
    @Published var automatic=true
    @Published var peak=0.0
    @Published var stopped=false
    @Published var copied=false
    @Published var installed=false
    @Published var usage:Int32 = -1
    private var timer:Timer?
    private var ticks=0
    private var lastTraffic=Date.distantPast
    private var lastPlay=Date.distantPast
    @Published var stalled=false
    var path:String {
        let dir=FileManager.default.urls(for:.applicationSupportDirectory,in:.userDomainMask)[0]
        return dir.appendingPathComponent("PhoneMic",isDirectory:true).path
    }
    var base:String {String(current.URL.split(separator:"#").first ?? "")}
    var isServing:Bool{ !current.URL.isEmpty && current.Error.isEmpty }
    var status:String {
        if !isServing{return stopped ? ui("已关闭", "Stopped") : ui("未连接", "Offline")}
        if current.Muted{return ui("手机已静音", "Phone muted")}
        if stalled{return ui("音频中断", "Audio interrupted")}
        if current.Active{return current.Routing ? ui("正在传音", "Streaming") : current.Frames>0 ? ui("正在测音量", "Meter only") : ui("等待音频", "Waiting for audio")}
        return ui("等待手机连接", "Waiting for phone")
    }
    func appear(){
        guard timer==nil else{return}
        discover()
        if PMResumeStopped() == 1{stopped=true;refresh()}else{start()}
        PMUpdatesStarted(stopped || isServing || interfaces.isEmpty ? 1:0)
        releaseStatus()
        timer=Timer.scheduledTimer(withTimeInterval:0.1,repeats:true){ [weak self] _ in
            Task { @MainActor in self?.tick() }
        }
    }
    func discover(){
        interfaces=decode(PMAddresses()) ?? []
        if !interfaces.contains(where:{$0.IP==address}){
            let remembered=UserDefaults.standard.string(forKey:"selectedIP")
            address=interfaces.first(where:{$0.IP==remembered})?.IP ?? interfaces.first?.IP ?? ""
        }
    }
    func tick(){
        ticks+=1
        if ticks%40==0 {
            let before=address
            discover()
            if address != before && !stopped{start()}
        }
        if ticks%10==0 || current.Active {refresh()}
        if ticks%4==0{releaseStatus()}
    }
    func refresh(){
        guard let s:Snapshot=decode(PMStatus()) else{return}
        if s.URL != current.URL{qr=qrImage(s.URL);copied=false}
        installed=FileManager.default.fileExists(atPath:"/Library/Audio/Plug-Ins/HAL/PhoneMic.driver")
        if current.Frames != s.Frames || s.Muted || !s.Active {lastTraffic=Date()}
        if current.Played != s.Played || s.Muted || !s.Active {lastPlay=Date()}
        stalled=s.Active && !s.Muted && (Date().timeIntervalSince(lastTraffic)>2 || (s.AudioError==0 && Date().timeIntervalSince(lastPlay)>2))
        if ticks%10==0 || current.Driver != s.Driver { usage=pm_in_use() }
        current=s
        let db=20*log10(max(0.000001,s.Level))
        peak=s.Muted || !s.Active ? 0 : max(peak*0.78,min(1,max(0,(db+60)/60)))
    }
    func start(){
        stopped=false
        if !address.isEmpty{UserDefaults.standard.set(address,forKey:"selectedIP")}
        let dir=strdup(path),ip=strdup(address)
        defer{free(dir);free(ip)}
        PMStart(dir,ip,automatic ? 1 : 0)
        refresh()
    }
    func stop(){PMStop();stopped=true;refresh()}
    func rotate(){PMRotate();refresh()}
    func copyLink(){
        let board=NSPasteboard.general
        board.clearContents()
        board.setString(current.URL,forType:.string)
        copied=true
        DispatchQueue.main.asyncAfter(deadline:.now()+2){self.copied=false}
    }
    func install(){
        if let url=Bundle.main.url(forResource:"PhoneMic-Driver",withExtension:"pkg"){NSWorkspace.shared.open(url)}
    }
    func revealCertificate(){
        let url=URL(fileURLWithPath:current.CertPath)
        if FileManager.default.fileExists(atPath:url.path){NSWorkspace.shared.activateFileViewerSelecting([url])}
    }
}
let mintInk=Color(red:0.57,green:0.965,blue:0.80)
let dim=Color(red:0.686,green:0.784,blue:0.772)
let amber=Color(red:1,green:0.82,blue:0.6)
private let panelCard=Color(red:0.078,green:0.192,blue:0.212)

private struct ReceiverHeader:View {
    @ObservedObject var receiver:Receiver
    private static let buildVersion:String = {
        guard let value=PMBuildVersion() else{return ""}
        defer{free(value)}
        return String(cString:value)
    }()
    var version:String {Self.buildVersion}
    let title:String
    let warning:Bool
    var body:some View {
        HStack(spacing:11) {
            HStack(spacing:3) {
                let heights:[CGFloat]=[9,20,32,20,9]
                ForEach(heights.indices, id:\.self) { i in
                    Capsule().fill(mintInk).frame(width:4,height:heights[i])
                }
            }.accessibilityHidden(true)
            Text("Phone Mic").font(.system(size:26,weight:.semibold,design:.rounded))
            Text("v"+version).font(.system(size:13)).foregroundStyle(dim)
            Spacer()
            Button(action:receiver.updateAction) {
                Label(receiver.release.Text,systemImage:receiver.release.Offer ? "arrow.down.circle.fill" : "arrow.triangle.2.circlepath")
                    .font(.system(size:12,weight:.medium)).lineLimit(1)
                    .foregroundStyle(receiver.release.Offer ? Color.black : mintInk)
                    .padding(.vertical,8).padding(.horizontal,12)
                    .background(receiver.release.Offer ? mintInk : mintInk.opacity(0.09),in:Capsule())
            }.buttonStyle(.plain).disabled(receiver.release.Disabled).help(receiver.release.Hint)
            HStack(spacing:8) {
                Circle().frame(width:8,height:8)
                Text(title).font(.system(size:13,weight:.medium))
            }
            .foregroundStyle(warning ? amber : mintInk)
            .padding(.vertical,8).padding(.horizontal,14)
            .background((warning ? amber : mintInk).opacity(0.10),in:Capsule())
        }
    }
}

struct Step:View{
    let n:String
    let title:String
    let subtitle:String
    var body:some View{
        HStack(alignment:.top,spacing:12){
            Text(n).font(.system(size:13,weight:.semibold,design:.rounded)).foregroundStyle(mintInk)
                .frame(width:25,height:25).background(mintInk.opacity(0.1),in:Circle())
            VStack(alignment:.leading,spacing:6){
                Text(title).font(.system(size:15,weight:.medium))
                Text(subtitle).foregroundStyle(dim).font(.system(size:13)).lineSpacing(4).fixedSize(horizontal:false,vertical:true)
            }
        }
    }
}
struct CertificateSheet:View{
    @ObservedObject var r:Receiver
    @Environment(\.dismiss) var dismiss
    var body:some View{
        VStack(alignment:.leading,spacing:16){
            Text(ui("验证本地 HTTPS 连接", "Verify the local HTTPS connection")).font(.title2.bold())
            Text(ui("浏览器要求麦克风网页使用 HTTPS。证书由这台 Mac 本地生成。请只在可信网络中使用，并核对手机显示的网址和证书。无法确认时请停止连接。", "Browsers require HTTPS to access a microphone. This Mac generates the certificate. Use a trusted network and check the address and certificate on your phone. Stop if you cannot verify both.")).lineSpacing(5)
            Text(r.base).textSelection(.enabled).foregroundStyle(mintInk)
            Text(ui("网站证书 · SHA-256", "Website certificate · SHA-256")).foregroundStyle(dim)
            Text(r.current.Leaf).font(.system(size:12,design:.monospaced)).textSelection(.enabled)
            Divider()
            Text(ui("如果系统不接受本地证书", "If your phone needs a trusted certificate")).font(.headline)
            Text(ui("可以通过隔空投送或 USB，将下方 .cer 公钥证书传到手机。在手机上核对指纹后，再决定是否信任。信任根证书会更改手机的安全设置。该证书仅用于此 IP，签发密钥已丢弃，不用时可移除。不要发送 identity.pem。", "Transfer only the public .cer via AirDrop or USB. Compare its fingerprint before trusting it. Adding a root changes your phone’s trust settings. The signing key was discarded after issuing the certificate for this IP. Remove trust after use. Never share identity.pem.")).lineSpacing(5)
            Text(ui("本地根证书 · SHA-256", "Local root · SHA-256")).foregroundStyle(dim)
            Text(r.current.Root).font(.system(size:12,design:.monospaced)).textSelection(.enabled)
            HStack{
                Button(ui("在访达显示 .cer", "Show .cer in Finder"),action:r.revealCertificate)
                if let url=Bundle.main.url(forResource:ui("使用说明", "Mac"),withExtension:"txt"){Button(ui("完整说明", "Full guide")){NSWorkspace.shared.open(url)}}
                Spacer()
                Button(ui("完成", "Done")){dismiss()}.keyboardShortcut(.defaultAction)
            }
        }.frame(width:485).padding(26).preferredColorScheme(.dark)
    }
}
struct Panel:View{
    @StateObject var r:Receiver
    init(receiver: Receiver? = nil) {
        _r = StateObject(wrappedValue: receiver ?? Receiver())
    }
    @State private var certificates=false
    @State private var soundUnavailable=false
    var body:some View{
        let s=r.current
        let up=r.isServing
        VStack(alignment:.leading,spacing:20){
            ReceiverHeader(receiver:r,title:r.status,warning:!up || r.stalled || s.Muted || (s.Active && s.AudioError != 0))
            HStack(alignment:.center,spacing:30){
                VStack(spacing:12){
                    ZStack{
                        RoundedRectangle(cornerRadius:18).fill(up ? Color.white : .white.opacity(0.06))
                        if let qr=r.qr,up{
                            Image(nsImage:qr).interpolation(.none).resizable().scaledToFit().padding(18).accessibilityLabel(ui("手机配对二维码", "Pairing QR code"))
                        }else{Image(systemName:"wifi.slash").font(.system(size:46)).foregroundStyle(dim)}
                    }.frame(width:220,height:220)
                    if up{
                        HStack(spacing:10){
                            Text(ui("配对码", "PIN")).font(.system(size:12)).foregroundStyle(dim)
                            Text(String(s.PIN.prefix(4))+" "+String(s.PIN.suffix(4))).font(.system(size:18,weight:.medium,design:.monospaced)).textSelection(.enabled)
                        }
                    }else{Text(ui("连接已关闭", "Receiver stopped")).foregroundStyle(dim)}
                }
                VStack(alignment:.leading,spacing:19){
                    if up{
                        Step(n:"1",title:ui("用手机相机扫码", "Scan with your phone"),subtitle:ui("手机和 Mac 连接同一局域网。用 Safari 或 Chrome 打开链接。", "Join the same network as this Mac. Open the link in Safari or Chrome."))
                        Step(n:"2",title:ui("点击「开始传音」", "Tap “Start streaming”"),subtitle:ui("允许网页访问手机麦克风，保持页面在前台。", "Allow microphone access and keep the page visible."))
                        Step(n:"3",title:s.Driver ? ui("选择 Phone Mic 作为输入", "Choose Phone Mic as input") : r.installed ? ui("等待系统加载驱动", "Waiting for the driver") : ui("安装虚拟麦克风", "Install the virtual microphone"),subtitle:s.Driver ? ui("在录音或通话 App 中选择 Phone Mic，并允许该 App 使用麦克风。", "Select it in your recording or calling app and allow microphone access.") : r.installed ? ui("如果仍未识别，请保存工作并重启 Mac，再打开 Phone Mic。", "If the input is missing, save your work, restart your Mac and reopen Phone Mic.") : ui("当前可测试音量。安装 Mac 驱动后即可在其他 App 中使用。", "You can test levels now. Install the Mac driver to use the mic in other apps."))
                    }else{
                        Text(ui("手机麦克风", "Phone microphone")).font(.title2.bold())
                        Text(r.stopped ? ui("开始接收后，手机即可扫码连接。", "Start the receiver to display a pairing code.") : s.Error).foregroundStyle(dim).fixedSize(horizontal:false,vertical:true)
                    }
                    VStack(alignment:.leading,spacing:9) {
                        HStack(spacing:12){
                            if !s.Driver && !r.installed{Button(ui("安装 Mac 驱动", "Install driver"),action:r.install).buttonStyle(.borderedProminent).tint(Color(red:0.1,green:0.5,blue:0.43))}
                            Button(ui("接入其他 App", "Connect an app")){GuideWindow.shared.show()}.buttonStyle(.borderedProminent).tint(Color(red:0.11,green:0.48,blue:0.40))
                        }
                        HStack(spacing:15) {
                            if up{Button(ui("证书说明", "Certificates")){certificates=true}.buttonStyle(.link).foregroundStyle(mintInk)}
                            Button(ui("帮助", "Help")){
                                if let url=Bundle.main.url(forResource:ui("使用说明", "Mac"),withExtension:"txt"){NSWorkspace.shared.open(url)}
                            }.buttonStyle(.link).foregroundStyle(mintInk)
                        }.font(.callout)
                    }
                }.frame(maxWidth:.infinity,alignment:.leading)
            }.frame(minHeight:270)
            VStack(alignment:.leading,spacing:12){
                HStack{
                    Label(s.Active ? s.Client : ui("手机音量", "Phone level"),systemImage:s.Muted ? "mic.slash":"mic")
                    Spacer()
                    if s.Driver && r.usage >= 0 {
                        Label(r.usage == 1 ? ui("输入使用中", "Input in use") : ui("输入空闲", "Input idle"),systemImage:r.usage == 1 ? "waveform" : "waveform.slash")
                            .font(.system(size:12)).foregroundStyle(r.usage == 1 ? mintInk : dim)
                            .help(ui("表示是否有 Mac 应用打开了 Phone Mic。系统声音设置的电平表也会使用此输入。", "Shows whether a Mac app is using Phone Mic. The Sound settings meter also reads the input."))
                    }
                    Button(ui("声音设置", "Sound settings")){soundUnavailable = !SystemPage.sound.open()}.buttonStyle(.link).foregroundStyle(mintInk)
                    Divider().frame(height:13)
                    let error=s.Active && s.AudioError != 0
                    Text(r.stalled ? ui("没有音频，请重新连接", "No audio · Reconnect") : error ? (s.Driver ? ui("驱动未连接，请重新传音", "Driver offline · Restart stream") : ui("仅测音量", "Meter only")) : s.Default ? ui("Phone Mic · 默认输入", "Phone Mic · Default") : s.Driver ? ui("Phone Mic · 可用", "Phone Mic · Ready") : ui("尚未加载驱动", "Driver not loaded"))
                        .foregroundStyle(error || r.stalled || !s.Driver ? amber : dim)
                }.font(.system(size:13))
                HStack(spacing:3){
                    ForEach(0..<52,id:\.self){i in
                        Capsule().fill(Double(i)/52 < r.peak ? (i>=47 ? amber : mintInk) : Color.white.opacity(0.13)).frame(height:10)
                    }
                }
                HStack{
                    Toggle(ui("传音时切换默认输入，结束后恢复", "Use as default input while streaming, then restore"),isOn:Binding(get:{r.automatic},set:{v in r.automatic=v;if up{r.start()}})).disabled(s.Active).toggleStyle(.checkbox).font(.system(size:12)).foregroundStyle(dim)
                    Spacer()
                    if s.Active{Button(ui("断开并换码", "Disconnect & reset"),action:r.rotate).foregroundStyle(amber)}
                    else if up{Button(ui("更换配对码", "Reset PIN"),action:r.rotate).buttonStyle(.link).foregroundStyle(mintInk)}
                }
            }.padding(16).background(panelCard,in:RoundedRectangle(cornerRadius:16))
            HStack(spacing:12){
                if !r.interfaces.isEmpty{
                    Picker(ui("网络", "Network"),selection:Binding(get:{r.address},set:{v in r.address=v;r.start()})){
                        ForEach(r.interfaces,id:\.IP){i in Text(i.label).tag(i.IP)}
                    }.labelsHidden().frame(width:193).disabled(s.Active)
                }
                if up{
                    Text(r.base).font(.system(size:12,design:.monospaced)).textSelection(.enabled).foregroundStyle(dim).lineLimit(1)
                    Button{r.copyLink()}label:{Image(systemName:r.copied ? "checkmark":"doc.on.doc")}.help(ui("复制含配对密钥的链接，请勿公开", "Copy the private pairing link. Keep it secret.")).buttonStyle(.plain)
                }
                Spacer()
                if up{Button(ui("停止接收", "Stop receiving"),action:r.stop)}else{Button(ui("开始接收", "Start receiving")){r.discover();r.start()}}
            }
        }.padding(.horizontal,28).padding(.top,25).padding(.bottom,26)
        .frame(width:656)
        .background(Color(red:0.043,green:0.125,blue:0.145).ignoresSafeArea())
        .preferredColorScheme(.dark)
        #if !GUIDE_TEST
        .onAppear{r.appear()}
        .onDisappear{GuideWindow.shared.close(); r.stop()}
        #endif
        .alert(ui("请打开系统设置 → 声音 → 输入", "Open System Settings → Sound → Input"),isPresented:$soundUnavailable){Button(ui("好", "OK")){}}
        .sheet(isPresented:$certificates){CertificateSheet(r:r)}
    }
}
final class AppDelegate:NSObject,NSApplicationDelegate{
    func applicationShouldTerminateAfterLastWindowClosed(_ sender:NSApplication)->Bool{true}
    func applicationWillTerminate(_ notification:Notification){PMUpdatesStop();PMStop()}
}
#if !GUIDE_TEST
@main struct PhoneMic:App{
    @NSApplicationDelegateAdaptor(AppDelegate.self) var delegate
    var body:some Scene{
        Window("Phone Mic",id:"main"){Panel()}
            .windowResizability(.contentSize).windowStyle(.hiddenTitleBar)
            .commands{
                CommandGroup(replacing:.newItem){
                    Button(ui("接入其他 App…", "Connect an app…")){GuideWindow.shared.show()}.keyboardShortcut("g",modifiers:[.command,.option])
                }
            }
    }
}
#endif
