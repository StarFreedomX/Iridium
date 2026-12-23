// What draws the effort slider's fill (chat/liquid.ts moves it): one small WebGL2 canvas, the whole of
// it one shader, so a frame costs the page a few numbers handed over. It is of one gradient, 通用渐变's
// (styles.css --wave-*), light and with its hue's neighbours in it, which streams carry on and back: no
// colours stirred together, which came out dirty (kumo, 2026-12-23: 色彩有点难看).

const VERTEX = `#version 300 es
void main() { gl_Position = vec4(gl_VertexID == 1 ? 3. : -1., gl_VertexID == 2 ? 3. : -1., 0., 1.); }`;

const FRAGMENT = `#version 300 es
precision highp float;
uniform vec4 box;   // the canvas's height (css px), its pixels to one, where the fill ends, its length
uniform vec3 run;   // how far the colours have drifted (px), the time (s), the level (0..1)
uniform vec3 ink[3]; // the gradient, tail to head: lightness, chroma, hue (radians)
out vec4 color;

void main() {
  float r = box.x * .5;
  vec2 p = gl_FragCoord.xy / box.y - vec2(0., r);
  float d = length(vec2(p.x - clamp(p.x, r, box.z), p.y)) - r;
  float cover = clamp(.5 - d * box.y, 0., 1.);
  if (cover <= 0.) { color = vec4(0.); return; }

  // The streams: carried along with the flow, ahead in the middle of the track, bent by one another.
  float v = p.y / r;
  vec2 q = vec2((p.x - run.x) / r * .2 + .42 * v * v, v * .46);
  float t = run.y;
  q += (.5 + .2 * run.z) * sin(vec2(1.7, 1.5) * q.yx + vec2(t * .31, -t * .23));
  q += .3 * sin(2.9 * q.yx + vec2(2.3 - t * .27, 1.1 + t * .21));
  // The gradient's place, tail to head, carried on or back by the streams.
  float g = .12 + .62 * p.x / box.w + .24 * sin(1.5 * q.x + 1.7 * q.y) + .12 * sin(1.1 * q.x - 1.9 * q.y + 2.1 + t * .13);
  g = clamp(g, 0., 1.);
  vec3 l = g < .5 ? mix(ink[0], ink[1], smoothstep(0., 1., g * 2.) * .5 + g) : mix(ink[1], ink[2], smoothstep(0., 1., g * 2. - 1.) * .5 + g - .5);
  float silk = .5 + .5 * sin(2.6 * q.x + 4.1 * q.y - .8);
  l.x += .035 * silk * silk * silk;
  // A little roundness: a soft light from above.
  l.x += .022 * smoothstep(-.4, 1., v) - .018 * smoothstep(.1, 1., -v);
  vec3 c = vec3(l.x, l.y * cos(l.z), l.y * sin(l.z));

  vec3 m = vec3(c.x + .3963377774 * c.y + .2158037573 * c.z, c.x - .1055613458 * c.y - .0638541728 * c.z, c.x - .0894841775 * c.y - 1.291485548 * c.z);
  m *= m * m;
  vec3 rgb = clamp(vec3(4.0767416621 * m.x - 3.3077115913 * m.y + .2309699292 * m.z, -1.2684380046 * m.x + 2.6097574011 * m.y - .3413193965 * m.z, -.0041960863 * m.x - .7034186147 * m.y + 1.707614701 * m.z), 0., 1.);
  rgb = mix(12.92 * rgb, 1.055 * pow(rgb, vec3(1. / 2.4)) - .055, step(.0031308, rgb));
  // A grain under one step of a colour: no bands in so slow a gradient.
  rgb += (fract(52.9829189 * fract(dot(gl_FragCoord.xy, vec2(.06711056, .00583715)))) - .5) / 255.;
  color = vec4(rgb, 1.) * cover;
}`;

/** An oklch colour: lightness, chroma, hue. */
export type Lch = [number, number, number];

/** A computed oklch() colour's parts (every --wave-* is one). */
export const lch = (css: string): Lch => {
  const [l, c, h] = (/\(([^/)]*)/.exec(css)?.[1] ?? "").trim().split(/\s+/).map((x) => parseFloat(x) || 0);
  return [l ?? 0, c ?? 0, h ?? 0];
};

/** The drifting hues' arc: teal to peach. */
const ARC = [200, 415] as const;
/** The fill's gradient, tail to head, from --wave-a and --wave-b, at a level (0..1): light, never
 *  toward --wave-deep (small, a warm one is brown there). The drifting one goes over to its neighbours
 *  either side, the farther the higher the level, within its arc from teal round by blue and rose to
 *  peach (wavehue.ts: no green); one colour stays one. */
export function inks(a: Lch, b: Lch, level: number): Float32Array {
  const drifts = a[1] > 0 && Math.abs(b[2] - a[2]) > 1, wide = drifts ? 20 + 32 * level : 0;
  const h = drifts && a[2] < 180 ? a[2] + 360 : a[2];
  const from = drifts ? Math.min(ARC[1] - wide, Math.max(ARC[0], h - wide * 0.3)) : h;
  // Stronger than on a large ground: the fill is small.
  const rad = Math.PI / 180, rich = drifts ? 1.33 : 1;
  return new Float32Array([
    a[0] - 0.015, a[1] * rich, from * rad,
    a[0] + 0.04, a[1] * rich, (from + wide / 2) * rad,
    b[0] + 0.05, b[1] * rich, (from + wide) * rad,
  ]);
}

/** What a frame shows: end is the middle of the fill's round end, px from the left. */
export type Shown = { width: number; height: number; end: number; flow: number; time: number; level: number; inks: Float32Array };

export type Painter = { canvas: HTMLCanvasElement; paint(s: Shown): void; lost(): boolean };

function painter(): Painter | null {
  const canvas = document.createElement("canvas");
  canvas.className = "absolute inset-0 size-full";
  const gl = canvas.getContext("webgl2", { alpha: true, premultipliedAlpha: true, antialias: false, depth: false, stencil: false, powerPreference: "low-power" });
  if (!gl) return null;
  const program = gl.createProgram();
  for (const [type, text] of [[gl.VERTEX_SHADER, VERTEX], [gl.FRAGMENT_SHADER, FRAGMENT]] as const) {
    const s = gl.createShader(type)!;
    gl.shaderSource(s, text);
    gl.compileShader(s);
    gl.attachShader(program, s);
  }
  gl.linkProgram(program);
  if (!gl.getProgramParameter(program, gl.LINK_STATUS)) return null;
  gl.useProgram(program);
  const [box, run, ink] = ["box", "run", "ink"].map((n) => gl.getUniformLocation(program, n)) as [WebGLUniformLocation, WebGLUniformLocation, WebGLUniformLocation];
  return {
    canvas,
    lost: () => gl.isContextLost(),
    paint({ width, height, end, flow, time, level, inks }) {
      const dpr = Math.min(3, devicePixelRatio || 1), w = Math.round(width * dpr), h = Math.round(height * dpr);
      if (canvas.width !== w || canvas.height !== h) ((canvas.width = w), (canvas.height = h), gl.viewport(0, 0, w, h));
      gl.uniform4f(box, height, dpr, end, width);
      gl.uniform3f(run, flow, time, level);
      gl.uniform3fv(ink, inks);
      gl.drawArrays(gl.TRIANGLES, 0, 3);
    },
  };
}

// One is kept from slider to slider: a menu opened again has its fill with no context made anew.
const spare: Painter[] = [];
/** A painter, or null with no WebGL2 here. */
export const takePainter = (): Painter | null => {
  const p = spare.pop();
  return p && !p.lost() ? p : painter();
};
export const givePainter = (p: Painter) => void (p.canvas.remove(), spare.length || p.lost() || spare.push(p));
