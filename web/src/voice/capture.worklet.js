// The microphone's samples, out of the audio thread in blocks of 20 ms, each with the context's
// time of its first sample (engine.ts turns it into the room's clock). Plain JS: loaded as a file
// of its own by audioWorklet.addModule (the page's CSP takes no blob).
//
// One gain on the way, hush, moved a little a sample, never stepped (a step is a click, sent to
// everyone): down to nothing and back, around what would cut the sound (muting, another
// microphone, the encoder set again). No gate (kumo, 2026-12-09: its way of judging a voice was
// wrong); a silent microphone costs nothing anyway, its encoder sending next to nothing (DTX).
const ATTACK = Math.round(sampleRate * 0.005);

class Capture extends AudioWorkletProcessor {
  constructor() {
    super();
    this.size = Math.round(sampleRate / 50);
    this.buf = new Float32Array(this.size);
    this.n = 0;
    this.hush = false;
    this.gain = 1;
    this.port.onmessage = (e) => {
      if (e.data.hush !== undefined) this.hush = e.data.hush;
    };
  }
  process(inputs) {
    const ch = inputs[0] && inputs[0][0];
    if (!ch) return true;
    let i = 0;
    while (i < ch.length) {
      const take = Math.min(ch.length - i, this.size - this.n);
      this.buf.set(ch.subarray(i, i + take), this.n);
      this.n += take;
      i += take;
      if (this.n === this.size) {
        const pcm = this.buf;
        const want = this.hush ? 0 : 1;
        for (let j = 0; j < pcm.length; j++) {
          this.gain = want > this.gain ? Math.min(1, this.gain + 1 / ATTACK) : Math.max(want, this.gain - 1 / ATTACK);
          pcm[j] *= this.gain;
        }
        // The block's first sample, by the context's clock now: not counted up from the start, as
        // the node is not run while nothing is joined to it (another microphone coming).
        this.port.postMessage({ pcm, t: (currentFrame + i - this.size) / sampleRate }, [pcm.buffer]);
        this.buf = new Float32Array(this.size);
        this.n = 0;
      }
    }
    return true;
  }
}
registerProcessor("ir-voice-capture", Capture);
