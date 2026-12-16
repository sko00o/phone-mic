// A mono packet is 40 ms. The worklet stays connected to a silent output so
// mobile browsers schedule it without playing any speech back to the phone.
class Capture extends AudioWorkletProcessor {
  constructor(){
    super()
    this.frame=new Float32Array(Math.round(sampleRate*.04))
    this.at=0
  }
  process(inputs){
    const ch=inputs[0][0]
    if(ch)for(let i=0;i<ch.length;i++){
      this.frame[this.at++]=ch[i]
      if(this.at===this.frame.length){
        const block=this.frame
        this.frame=new Float32Array(block.length)
        this.at=0
        this.port.postMessage(block,[block.buffer])
      }
    }
    return true
  }
}
registerProcessor("phone-mic",Capture)
