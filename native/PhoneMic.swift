import SwiftUI
import AppKit
import CoreImage
import CoreImage.CIFilterBuiltins

struct Endpoint: Decodable, Hashable {
    var IP, Interface: String
    var label: String { (Interface == "en0" ? "以太网" : Interface == "en1" ? "Wi-Fi" : Interface) + "  ·  " + IP }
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
@MainActor final class Receiver:ObservableObject {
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
        if !isServing{return stopped ? "已关闭" : "未连接"}
        if current.Muted{return "手机已静音"}
        if stalled{return "音频中断"}
        if current.Active{return current.Routing ? "正在传音" : current.Frames>0 ? "正在测音量" : "等待音频"}
        return "等待手机连接"
    }
    func appear(){
        guard timer==nil else{return}
        discover()
        start()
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
let mintInk=Color(red:0.54,green:0.97,blue:0.79)
let dim=Color(red:0.67,green:0.77,blue:0.76)
let amber=Color(red:1,green:0.82,blue:0.6)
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
            Text("验证本地 HTTPS 连接").font(.title2.bold())
            Text("浏览器要求麦克风网页使用 HTTPS。证书由这台 Mac 本地生成。请只在可信网络中使用，并核对手机显示的网址和证书。无法确认时请停止连接。").lineSpacing(5)
            Text(r.base).textSelection(.enabled).foregroundStyle(mintInk)
            Text("网站证书 · SHA-256").foregroundStyle(dim)
            Text(r.current.Leaf).font(.system(size:12,design:.monospaced)).textSelection(.enabled)
            Divider()
            Text("如果系统不接受本地证书").font(.headline)
            Text("可以通过隔空投送或 USB，将下方 .cer 公钥证书传到手机。在手机上核对指纹后，再决定是否信任。信任根证书会更改手机的安全设置。该证书仅用于此 IP，签发密钥已丢弃，不用时可移除。不要发送 identity.pem。").lineSpacing(5)
            Text("本地根证书 · SHA-256").foregroundStyle(dim)
            Text(r.current.Root).font(.system(size:12,design:.monospaced)).textSelection(.enabled)
            HStack{
                Button("在访达显示 .cer",action:r.revealCertificate)
                if let url=Bundle.main.url(forResource:"使用说明",withExtension:"txt"){Button("完整说明"){NSWorkspace.shared.open(url)}}
                Spacer()
                Button("完成"){dismiss()}.keyboardShortcut(.defaultAction)
            }
        }.frame(width:485).padding(26).preferredColorScheme(.dark)
    }
}
struct Panel:View{
    @StateObject var r=Receiver()
    @State private var certificates=false
    @State private var soundUnavailable=false
    var body:some View{
        let s=r.current
        let up=r.isServing
        VStack(alignment:.leading,spacing:20){
            HStack(spacing:11){
                Image(systemName:"waveform").font(.system(size:26,weight:.medium)).foregroundStyle(mintInk)
                Text("Phone Mic").font(.system(size:26,weight:.semibold,design:.rounded))
                Text("虚拟麦克风").font(.system(size:13)).foregroundStyle(dim)
                Spacer()
                Circle().fill(up && !r.stalled ? mintInk : amber).frame(width:8,height:8)
                Text(r.status).font(.system(size:13,weight:.medium)).foregroundStyle(up && !r.stalled ? mintInk : amber)
            }
            HStack(alignment:.center,spacing:30){
                VStack(spacing:12){
                    ZStack{
                        RoundedRectangle(cornerRadius:18).fill(up ? Color.white : .white.opacity(0.06))
                        if let qr=r.qr,up{
                            Image(nsImage:qr).interpolation(.none).resizable().scaledToFit().padding(18).accessibilityLabel("手机配对二维码")
                        }else{Image(systemName:"wifi.slash").font(.system(size:46)).foregroundStyle(dim)}
                    }.frame(width:220,height:220)
                    if up{
                        HStack(spacing:10){
                            Text("配对码").font(.system(size:12)).foregroundStyle(dim)
                            Text(String(s.PIN.prefix(4))+" "+String(s.PIN.suffix(4))).font(.system(size:18,weight:.medium,design:.monospaced)).textSelection(.enabled)
                        }
                    }else{Text("连接已关闭").foregroundStyle(dim)}
                }
                VStack(alignment:.leading,spacing:19){
                    if up{
                        Step(n:"1",title:"用手机相机扫码",subtitle:"手机和 Mac 连接同一局域网。用 Safari 或 Chrome 打开链接。")
                        Step(n:"2",title:"点击「开始传音」",subtitle:"允许网页访问手机麦克风，保持页面在前台。")
                        Step(n:"3",title:s.Driver ? "选择 Phone Mic 作为输入" : r.installed ? "等待系统加载驱动" : "安装虚拟麦克风",subtitle:s.Driver ? "在录音或通话 App 中选择 Phone Mic，并允许该 App 使用麦克风。" : r.installed ? "如果仍未识别，请保存工作并重启 Mac，再打开 Phone Mic。" : "当前可测试音量。安装 Mac 驱动后即可在其他 App 中使用。")
                    }else{
                        Text("手机麦克风").font(.title2.bold())
                        Text(r.stopped ? "开始接收后，手机即可扫码连接。" : s.Error).foregroundStyle(dim).fixedSize(horizontal:false,vertical:true)
                    }
                    HStack(spacing:12){
                        if !s.Driver && !r.installed{Button("安装 Mac 驱动",action:r.install).buttonStyle(.borderedProminent).tint(Color(red:0.1,green:0.5,blue:0.43))}
                        Button("接入其他 App"){GuideWindow.shared.show()}.buttonStyle(.borderedProminent).tint(Color(red:0.11,green:0.48,blue:0.40))
                        if up{Button("证书说明"){certificates=true}.buttonStyle(.link).foregroundStyle(mintInk)}
                        if let url=Bundle.main.url(forResource:"使用说明",withExtension:"txt"){Button("帮助"){NSWorkspace.shared.open(url)}.buttonStyle(.link).foregroundStyle(mintInk)}
                    }
                }.frame(maxWidth:.infinity,alignment:.leading)
            }.frame(minHeight:270)
            VStack(alignment:.leading,spacing:12){
                HStack{
                    Label(s.Active ? s.Client : "手机音量",systemImage:s.Muted ? "mic.slash":"mic")
                    Spacer()
                    if s.Driver && r.usage >= 0 {
                        Label(r.usage == 1 ? "输入使用中" : "输入空闲",systemImage:r.usage == 1 ? "waveform" : "waveform.slash")
                            .font(.system(size:12)).foregroundStyle(r.usage == 1 ? mintInk : dim)
                            .help("表示是否有 Mac 应用打开了 Phone Mic。系统声音设置的电平表也会使用此输入。")
                    }
                    Button("声音设置"){soundUnavailable = !SystemPage.sound.open()}.buttonStyle(.link).foregroundStyle(mintInk)
                    Divider().frame(height:13)
                    let error=s.Active && s.AudioError != 0
                    Text(r.stalled ? "没有音频，请重新连接" : error ? (s.Driver ? "驱动未连接，请重新传音" : "仅测音量") : s.Default ? "Phone Mic · 默认输入" : s.Driver ? "Phone Mic · 可用" : "尚未加载驱动")
                        .foregroundStyle(error || r.stalled || !s.Driver ? amber : dim)
                }.font(.system(size:13))
                HStack(spacing:3){
                    ForEach(0..<52,id:\.self){i in
                        Capsule().fill(Double(i)/52 < r.peak ? (i>=47 ? amber : mintInk) : Color.white.opacity(0.13)).frame(height:10)
                    }
                }
                HStack{
                    Toggle("传音时切换默认输入，结束后恢复",isOn:Binding(get:{r.automatic},set:{v in r.automatic=v;if up{r.start()}})).disabled(s.Active).toggleStyle(.checkbox).font(.system(size:12)).foregroundStyle(dim)
                    Spacer()
                    if s.Active{Button("断开并换码",action:r.rotate).foregroundStyle(amber)}
                    else if up{Button("更换配对码",action:r.rotate).buttonStyle(.link).foregroundStyle(mintInk)}
                }
            }.padding(16).background(Color.white.opacity(0.045),in:RoundedRectangle(cornerRadius:16))
            HStack(spacing:12){
                if !r.interfaces.isEmpty{
                    Picker("网络",selection:Binding(get:{r.address},set:{v in r.address=v;r.start()})){
                        ForEach(r.interfaces,id:\.IP){i in Text(i.label).tag(i.IP)}
                    }.labelsHidden().frame(width:193).disabled(s.Active)
                }
                if up{
                    Text(r.base).font(.system(size:12,design:.monospaced)).textSelection(.enabled).foregroundStyle(dim).lineLimit(1)
                    Button{r.copyLink()}label:{Image(systemName:r.copied ? "checkmark":"doc.on.doc")}.help("复制含配对密钥的链接，请勿公开").buttonStyle(.plain)
                }
                Spacer()
                if up{Button("停止接收",action:r.stop)}else{Button("开始接收"){r.discover();r.start()}}
            }
        }.padding(.horizontal,28).padding(.top,25).padding(.bottom,26)
        .frame(width:656)
        .background(LinearGradient(colors:[Color(red:0.07,green:0.19,blue:0.2),Color(red:0.04,green:0.10,blue:0.13)],startPoint:.topLeading,endPoint:.bottomTrailing).ignoresSafeArea())
        .preferredColorScheme(.dark)
        .onAppear{r.appear()}
        .onDisappear{GuideWindow.shared.close(); r.stop()}
        .alert("请打开系统设置 → 声音 → 输入",isPresented:$soundUnavailable){Button("好"){}}
        .sheet(isPresented:$certificates){CertificateSheet(r:r)}
    }
}
final class AppDelegate:NSObject,NSApplicationDelegate{
    func applicationShouldTerminateAfterLastWindowClosed(_ sender:NSApplication)->Bool{true}
    func applicationWillTerminate(_ notification:Notification){PMStop()}
}
#if !GUIDE_TEST
@main struct PhoneMic:App{
    @NSApplicationDelegateAdaptor(AppDelegate.self) var delegate
    var body:some Scene{
        Window("Phone Mic",id:"main"){Panel()}
            .windowResizability(.contentSize).windowStyle(.hiddenTitleBar)
            .commands{
                CommandGroup(replacing:.newItem){
                    Button("接入其他 App…"){GuideWindow.shared.show()}.keyboardShortcut("g",modifiers:[.command,.option])
                }
            }
    }
}
#endif
