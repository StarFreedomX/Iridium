// What draws the effort slider's jelly and its knob (chat/liquid.ts moves them): one small WebGL2 canvas
// over the track and a little round it, where the jelly may leap out, the whole of it one shader.
// Its colours are 通用渐变's hues (styles.css --wave-*) as strong as a screen shows them: a thin bar
// in the strength of a large ground looked washed out (kumo, 2026-12-23).

const VERTEX = `#version 300 es
void main() { gl_Position = vec4(gl_VertexID == 1 ? 3. : -1., gl_VertexID == 2 ? 3. : -1., 0., 1.); }`;

/** Places along the track its surface is told at; blobs thrown off it and bubbles about it, at most. */
export const NODES = 64, BLOBS = 8, BUBBLES = 96;
/** How far the canvas goes past the track, px. */
export const ROOM = { side: 16, top: 46, foot: 24 };

// What both shaders have: the measures, the colours, the knob.
const SHARED = `
vec3 rgb(vec3 l) {
  vec3 c = vec3(l.x, l.y * cos(l.z), l.y * sin(l.z));
  vec3 m = vec3(c.x + .3963377774 * c.y + .2158037573 * c.z, c.x - .1055613458 * c.y - .0638541728 * c.z, c.x - .0894841775 * c.y - 1.291485548 * c.z);
  m *= m * m;
  vec3 o = clamp(vec3(4.0767416621 * m.x - 3.3077115913 * m.y + .2309699292 * m.z, -1.2684380046 * m.x + 2.6097574011 * m.y - .3413193965 * m.z, -.0041960863 * m.x - .7034186147 * m.y + 1.707614701 * m.z), 0., 1.);
  return mix(12.92 * o, 1.055 * pow(o, vec3(1. / 2.4)) - .055, step(.0031308, o));
}

float ball(vec2 p) {
  p -= knob.xy;
  float c = cos(knob.w), s = sin(knob.w);
  p = vec2(c * p.x + s * p.y, c * p.y - s * p.x);
  vec2 f = vec2(knob.z, 1. / knob.z), q = p / f;
  return (length(q) - box.x - 2.) * length(q) / max(length(q / f), .001);
}
`;
const GIVEN = `#version 300 es
precision highp float;
uniform vec4 box;     // the track's half height and length (css px), the canvas's pixels to one, the stops
uniform vec4 knob;    // its middle, how much longer than round, its tilt
uniform vec3 ink[3];  // the gradient, tail to head: lightness, chroma, hue (radians)
`;

const FRAGMENT = `${GIVEN}
uniform vec3 run;     // how far the colours have drifted (px), the time (s), the level (0..1)
uniform sampler2D surface; // along the track: the jelly's upper and lower edge from its middle line, and their slopes
uniform vec4 blob[${BLOBS}];     // a blob's middle, its size, how much wider than round
out vec4 color;

// How far p is out of the jelly (px); the way it faces there; how much p is a blob's.
float jelly(vec2 p, out vec2 face, out float own) {
  float x = clamp(p.x, box.x, max(box.x, knob.x)), d;
  vec4 e = texture(surface, vec2((x / box.y * ${NODES - 1}. + .5) / ${NODES}., .5));
  if (x != p.x) {
    face = p - vec2(x, (e.x - e.y) * .5);
    d = length(face) - (e.x + e.y) * .5;
  } else {
    face = p.y > (e.x - e.y) * .5 ? vec2(-e.z, 1.) : vec2(-e.w, -1.);
    d = (face.y > 0. ? p.y - e.x : -p.y - e.y) / length(face);
  }
  face = normalize(face);
  float body = d;
  for (int i = 0; i < ${BLOBS} && blob[i].z > 0.; i++) {
    vec2 f = vec2(blob[i].w, 1. / blob[i].w), q = (p - blob[i].xy) / f;
    float l = length(q), o = (l - blob[i].z) * l / max(length(q / f), .001), w = 1. + blob[i].z * .8, k = max(w - abs(d - o), 0.) / w;
    d = min(d, o) - k * k * w * .25;
  }
  own = smoothstep(0., 2.5, body);
  return d;
}

vec3 paint(vec2 p) {
  float v = clamp(p.y / box.x, -1.6, 1.6), t = run.y;
  vec2 q = vec2((p.x - run.x) / box.x * .2 + .3 * v * v, v * .46);
  q += (.5 + .2 * run.z) * sin(vec2(1.7, 1.5) * q.yx + vec2(t * .31, -t * .23));
  q += .3 * sin(2.9 * q.yx + vec2(2.3 - t * .27, 1.1 + t * .21));
  float g = clamp(.1 + .7 * p.x / box.y + .24 * sin(1.5 * q.x + 1.7 * q.y) + .12 * sin(1.1 * q.x - 1.9 * q.y + 2.1 + t * .13), 0., 1.);
  return g < .5 ? mix(ink[0], ink[1], g * 2.) : mix(ink[1], ink[2], g * 2. - 1.);
}

${SHARED}
void main() {
  vec2 p = gl_FragCoord.xy / box.z - vec2(${ROOM.side}., ${ROOM.foot}. + box.x), face;
  float own;
  float d = jelly(p, face, own), up = dot(face, vec2(-.3, .954)), deep = -d, cover = clamp(.5 - d * box.z, 0., 1.);
  color = vec4(0.);
  if (cover > 0.) {
    vec3 l = paint(p);
    l.x += .03 * smoothstep(-1., 1., p.y / box.x) - .055 * exp(-deep / 3.) * smoothstep(.1, -.8, up) * (1. - own);
    vec3 c = rgb(l), mark = vec3(step(l.x, .89)); // on white (黑白 in the dark), marks are dark
    // The gloss under its upper edge, and the light come through at its foot; a blob is plain.
    float gloss = .62 * smoothstep(.55, .95, up) * smoothstep(1., 2.1, deep) * smoothstep(5.4, 3.2, deep) + .2 * smoothstep(-.5, -.95, up) * smoothstep(.8, 1.8, deep) * smoothstep(4., 2.2, deep);
    c = mix(c, vec3(1.), gloss * (1. - own));
    // The stops passed: notches in it.
    float gap = (box.y - 2. * box.x) / max(box.w - 1., 1.), k = floor((p.x - box.x) / gap + .5), stop = box.x + k * gap;
    if (k >= 0. && k < box.w && stop < knob.x - 2.) c = mix(c, mark, (.25 + .5 * mark.x) * clamp(.5 + (2. - length(p - vec2(stop, 0.))) * box.z, 0., 1.));
    color = vec4(c, 1.) * cover;
  }
  if (length(p - knob.xy) > box.x * 1.5 + 8.) return;
  float b = ball(p), shade = .3 * smoothstep(5., -2., ball(p + vec2(0., 1.6)));
  color = color * (1. - shade) + vec4(0., 0., 0., shade * (1. - color.a));
  float white = clamp(.5 - b * box.z, 0., 1.);
  if (white > 0.) {
    vec3 l = paint(knob.xy), w = mix(vec3(1.), rgb(vec3(min(l.x + .12, .86), max(l.y - .03, 0.), l.z)), .3 * smoothstep(.1, -1.2, (p.y - knob.y) / box.x) + .12 * smoothstep(-2.4, 0., b));
    color = mix(color, vec4(w, 1.), white);
  }
}`;

// The bubbles, each a plain round: white in the jelly, the jelly's colour out of it; popped, a ring that goes.
const BUBBLE_VERTEX = `${GIVEN}
uniform vec4 bubble[${BUBBLES}]; // its middle, its size, how far it has popped (0..1; 2 more: it is out of the jelly)
flat out vec4 tint;
flat out vec4 at; // its middle, its size, how far popped
${SHARED}
void main() {
  vec4 b = bubble[gl_VertexID];
  float free = step(1.5, b.w), popped = b.w - 2. * free, g = clamp(b.x / box.y, 0., 1.);
  vec3 l = g < .5 ? mix(ink[0], ink[1], g * 2.) : mix(ink[1], ink[2], g * 2. - 1.);
  float white = step(l.x, .89);
  tint = free > .5 ? vec4(rgb(l), .7) : vec4(vec3(white), .16 + .32 * white);
  at = vec4(b.xy, b.z * (1. + .5 * popped), popped);
  gl_PointSize = 2. * at.z * box.z + 2.;
  gl_Position = vec4((b.xy + vec2(${ROOM.side}., ${ROOM.foot}. + box.x)) / vec2(box.y + ${ROOM.side * 2}., box.x * 2. + ${ROOM.top + ROOM.foot}.) * 2. - 1., 0., 1.);
}`;
const BUBBLE_FRAGMENT = `${GIVEN}
flat in vec4 tint;
flat in vec4 at;
out vec4 color;
${SHARED}
void main() {
  vec2 q = (gl_PointCoord - .5) * vec2(1., -1.) * (2. * at.z + 2. / box.z);
  float l = length(q), a = clamp((at.z - l) * box.z + .5, 0., 1.);
  if (at.w > 0.) a *= clamp((l - at.z * (.25 + .75 * at.w)) * box.z + .5, 0., 1.) * (1. - .5 * at.w);
  // They come from behind the knob.
  a *= tint.a * clamp(ball(at.xy + q) * box.z + .5, 0., 1.);
  color = vec4(tint.rgb, 1.) * a;
}`;

/** An oklch colour: lightness, chroma, hue. */
export type Lch = [number, number, number];

/** A computed oklch() colour's parts (every --wave-* is one). */
export const lch = (css: string): Lch => {
  const [l, c, h] = (/\(([^/)]*)/.exec(css)?.[1] ?? "").trim().split(/\s+/).map((x) => parseFloat(x) || 0);
  return [l ?? 0, c ?? 0, h ?? 0];
};

/** Whether a screen (sRGB) has this colour. */
function shown(l: number, c: number, h: number) {
  const a = c * Math.cos(h), b = c * Math.sin(h);
  const x = (l + 0.3963377774 * a + 0.2158037573 * b) ** 3, y = (l - 0.1055613458 * a - 0.0638541728 * b) ** 3, z = (l - 0.0894841775 * a - 1.291485548 * b) ** 3;
  return [4.0767416621 * x - 3.3077115913 * y + 0.2309699292 * z, -1.2684380046 * x + 2.6097574011 * y - 0.3413193965 * z, -0.0041960863 * x - 0.7034186147 * y + 1.707614701 * z].every((v) => v >= -0.001 && v <= 1.001);
}
/** c, or as near it as a screen goes. */
function within(l: number, c: number, h: number) {
  if (shown(l, c, h)) return c;
  let lo = 0, hi = c;
  for (let i = 0; i < 12; i++) shown(l, (lo + hi) / 2, h) ? (lo = (lo + hi) / 2) : (hi = (lo + hi) / 2);
  return lo;
}

/** The drifting hues' arc, teal to peach, and the lightness each is at its strongest and brightest. */
const STRONG: [number, number][] = [[200, 0.8], [238, 0.7], [262, 0.62], [285, 0.61], [310, 0.65], [335, 0.68], [360, 0.68], [380, 0.68], [398, 0.71], [418, 0.76]];
const lightAt = (h: number) => {
  const i = Math.max(1, STRONG.findIndex(([x]) => x >= h)), [x0, l0] = STRONG[i - 1]!, [x1, l1] = STRONG[i]!;
  return l0 + (l1 - l0) * Math.min(1, Math.max(0, (h - x0) / (x1 - x0)));
};

/** The gradient, tail to head, from --wave-a and --wave-b, at a level (0..1). The drifting one goes over to
 *  its hue's neighbours, the farther the higher the level, and never to green (wavehue.ts); one colour
 *  stays one, and black and white stay so. */
export function inks(a: Lch, b: Lch, level: number): Float32Array {
  const rad = Math.PI / 180, out: number[] = [];
  if (a[1] > 0 && Math.abs(b[2] - a[2]) > 1) {
    const wide = 34 + 40 * level, from = Math.min(418 - wide, Math.max(200, a[2] - wide * 0.35));
    for (const k of [0, 0.5, 1]) {
      const at = from + wide * k, l = lightAt(at) + 0.03 * k;
      out.push(l, within(l, 0.27, at * rad) * 0.98, at * rad);
    }
  } else for (const [l, c, h] of [[a[0] - 0.03, a[1], a[2]], [a[0] + 0.02, a[1], a[2]], [b[0] + 0.02, b[1] * 1.15, a[2]]] as Lch[]) out.push(l, c ? within(l, c * 1.2, h * rad) : 0, h * rad);
  return new Float32Array(out);
}

/** What a frame shows. */
export type Shown = { width: number; height: number; stops: number; flow: number; time: number; level: number; knob: [number, number, number, number]; inks: Float32Array; surface: Float32Array; blobs: Float32Array; bubbles: Float32Array; many: number };

/** ready: its shader is worked out, which the browser does beside the page (a tenth of a second the first time). */
export type Painter = { canvas: HTMLCanvasElement; ready(): boolean; paint(s: Shown): void; lost(): boolean };

function painter(): Painter | null {
  const canvas = document.createElement("canvas");
  canvas.style.cssText = `position:absolute;max-width:none;left:${-ROOM.side}px;top:${-ROOM.top}px;width:calc(100% + ${ROOM.side * 2}px);height:calc(100% + ${ROOM.top + ROOM.foot}px)`;
  const gl = canvas.getContext("webgl2", { alpha: true, premultipliedAlpha: true, antialias: false, depth: false, stencil: false, powerPreference: "low-power" });
  if (!gl) return null;
  const made = [[VERTEX, FRAGMENT], [BUBBLE_VERTEX, BUBBLE_FRAGMENT]].map((texts) => {
    const program = gl.createProgram();
    texts.forEach((text, i) => {
      const s = gl.createShader(i ? gl.FRAGMENT_SHADER : gl.VERTEX_SHADER)!;
      gl.shaderSource(s, text);
      gl.compileShader(s);
      gl.attachShader(program, s);
    });
    gl.linkProgram(program);
    return program;
  });
  // Asked of before it is done, the page would wait for it.
  const beside = gl.getExtension("KHR_parallel_shader_compile");
  let to: { [name: string]: WebGLUniformLocation | null }[] | undefined, failed = false;
  gl.enable(gl.SCISSOR_TEST);
  gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA);
  gl.bindTexture(gl.TEXTURE_2D, gl.createTexture());
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE);
  return {
    canvas,
    lost: () => failed || gl.isContextLost(),
    ready() {
      if (to || failed || gl.isContextLost()) return !!to;
      if (beside && !made.every((m) => gl.getProgramParameter(m, beside.COMPLETION_STATUS_KHR))) return false;
      failed = !made.every((m) => gl.getProgramParameter(m, gl.LINK_STATUS));
      if (failed) return false;
      to = made.map((m) => Object.fromEntries(["box", "run", "knob", "ink", "blob", "bubble"].map((n) => [n, gl.getUniformLocation(m, n)])));
      return true;
    },
    paint(s) {
      const dpr = Math.min(2, devicePixelRatio || 1), w = Math.round((s.width + ROOM.side * 2) * dpr), h = Math.round((s.height + ROOM.top + ROOM.foot) * dpr);
      if (canvas.width !== w || canvas.height !== h) ((canvas.width = w), (canvas.height = h), gl.viewport(0, 0, w, h));
      // Only as far as there is anything: the knob with its shadow, the jelly, what it threw off.
      const half = s.height / 2, big = (half + 2) * Math.max(s.knob[2], 1 / s.knob[2]);
      let top = s.knob[1] + big + 5, foot = s.knob[1] - big - 7, right = s.knob[0] + big + 6, fat = 0;
      for (let i = 0; i < s.surface.length; i += 4) ((top = Math.max(top, s.surface[i]! + 1)), (foot = Math.min(foot, -s.surface[i + 1]! - 1)), (fat = Math.max(fat, s.surface[i]! + s.surface[i + 1]!)));
      right = Math.max(right, s.knob[0] + fat / 2 + 1);
      for (let i = 0; i < s.blobs.length; i += 4) {
        const r = s.blobs[i + 2]! * 1.7 + 3;
        if (s.blobs[i + 2]) ((top = Math.max(top, s.blobs[i + 1]! + r)), (foot = Math.min(foot, s.blobs[i + 1]! - r)), (right = Math.max(right, s.blobs[i]! + r)));
      }
      gl.scissor(0, 0, w, h);
      gl.clear(gl.COLOR_BUFFER_BIT);
      const from = Math.max(0, Math.floor((ROOM.foot + half + foot) * dpr));
      gl.scissor(0, from, Math.min(w, Math.ceil((ROOM.side + right) * dpr)), Math.min(h, Math.ceil((ROOM.foot + half + top) * dpr)) - from);
      const use = (n: number) => {
        gl.useProgram(made[n]!);
        gl.uniform4f(to![n]!.box!, s.height / 2, s.width, dpr, s.stops);
        gl.uniform4f(to![n]!.knob!, ...s.knob);
        gl.uniform3fv(to![n]!.ink!, s.inks);
      };
      use(0);
      gl.uniform3f(to![0]!.run!, s.flow, s.time, s.level);
      gl.uniform4fv(to![0]!.blob!, s.blobs);
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA16F, NODES, 1, 0, gl.RGBA, gl.FLOAT, s.surface);
      gl.drawArrays(gl.TRIANGLES, 0, 3);
      if (!s.many) return;
      use(1);
      gl.uniform4fv(to![1]!.bubble!, s.bubbles);
      gl.scissor(0, 0, w, h);
      gl.enable(gl.BLEND);
      gl.drawArrays(gl.POINTS, 0, s.many);
      gl.disable(gl.BLEND);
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
/** One made while the page is idle: the first slider opens with its jelly in it. */
export function painterAhead() {
  if (spare.length) return;
  const p = painter();
  if (!p) return;
  spare.push(p);
  const look = () => void (p.ready() || p.lost() || setTimeout(look, 50));
  look();
}
