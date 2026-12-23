// The planet on the plain pages (login, pairing, first use, the update's) and behind the home page's
// line: eight of them (kumo, 2026-12-22), each a sphere of our rounded cells, the
// nucleus of an iridium atom: round it its 77 electrons on their shells (2 8 18 32 15 2; planet.js
// SHELLS), tiles off the planet in its one colour, each with a tail of ever smaller ones (kumo, 2026-12-23). Drawn on the graphics card. All of it runs in a worker of its own, on an OffscreenCanvas,
// so a page busy loading never holds it up; on a Mac's WebKit and where there is none, in the page (planet.js, craft). It spins
// under a hand like a top, and a face held on it sticks to it.
//
// Served as it is to the gate pages and the starting page (/_ir/planet-engine.js), bundled by web/.
const LAND=["000000", "000000000", "0000000000000000", "0000011111000000000000", "0000000111111001000000000000", "0000001010011110000000000011000000", "0000001001100011110000000000011110000000", "0000000111111100111100000000000011111111111000", "0011111111111101001111000000111000111111111111111111", "1011111111111111011011100000000111111111111111111111111111", "0001111111111111100100011000100001111111111111111111111111111111", "000111111111111110011000010000000001110111111111111111111111111111110", "000011000111111111000111000000000000000110111111111111111111111111100001000", "00000000001111111111100111100000000000010011011111111111111111111111111000010000", "0000000000001111111111101111100000000000111011111111111111111111111111111111000100000", "000000000000011111111111111111100000000000001111111111111111111111111111111111111000000000", "00000000000000111111111111111100110000000000000111111111111111111111111111111111111110000000000", "0000000000000001111111111111111110000000000000000111111111111111111111111111111111111111000000000000", "00000000000000001111111111111111000000000000000000111111011100011111111111111111111111111110010000000000", "000000000000000001111111111111111000000000000000000111100010111111111111111111111111111111111000100000000000", "0000000000000000011111111111111110000000000000000000011100000010111111111111111111111111111110010001000000000000", "00000000000000000001111111111111110000000000000000000000101111000001111111111111111111111111111110010010000000000000", "000000000000000000001111111111111100000000000000000000000111111100000000111111111111111111111111111100011100000000000000", "000000000000000000000011111111111100000000000000000000000011111111101111111111111111111111111111111111100000000000000000000", "000000000000000000000001111111000010000000000000000000000001111111111111111111110111111111111111111111111100000000000000000000", "000000000000000000000000011111000001000000000000000000000001111111111111111111111110111111111111111111111111000000000000000000000", "000000000000000000000000000111000000000000000000000000000000111111111111111111101111111000011111111111111111101000000000000000000000", "00000000000000000000000000001110000001100000000000000000000001111111111111111111101111111000011111110111111110000000000000000000000000", "0000000000000000000000000000011101100000110000000000000000000011111111111111111111011111110000011111000111110100000000000000000000000000", "000000000000000000000000000000011111000000000000000000000000001111111111111111111111011110000000011100000111111000010000000000000000000000", "00000000000000000000000000000000000111000000000000000000000000011111111111111111111111111000000000011000000011111000010000000000000000000000", "000000000000000000000000000000000000010001110000000000000000000011111111111111111111111101000000000011000000010110000000000000000000000000000", "0000000000000000000000000000000000000010111111100000000000000000001111111111111111111111111000000000011000000000000000011000000000000000000000", "00000000000000000000000000000000000000000111111111000000000000000001111111111111111111111110000000000001000000010000010000000000000000000000000", "000000000000000000000000000000000000000001111111111100000000000000000000000111111111111111100000000000000000001111000110000000000000000000000000", "000000000000000000000000000000000000000011111111111100000000000000000000000011111111111111000000000000000000000110001110000000000000000000000000", "000000000000000000000000000000000000000011111111111111000000000000000000000011111111111110000000000000000000000011001110100001000000000000000000", "000000000000000000000000000000000000000011111111111111111000000000000000000011111111111100000000000000000000000001100100100001111100000000000000", "00000000000000000000000000000000000000011111111111111111110000000000000000001111111111100000000000000000000000000110000000000011110000000000000", "0000000000000000000000000000000000000000111111111111111110000000000000000000111111111110000000000000000000000000000100000000001101000000000000", "000000000000000000000000000000000000000011111111111111110000000000000000000011111111110000000000000000000000000000000000000000000000000000000", "00000000000000000000000000000000000000001111111111111110000000000000000000011111111111000100000000000000000000000000000011100100000000000000", "000000000000000000000000000000000000000001111111111111000000000000000000011111111111001100000000000000000000000000001111110110000000000000", "0000000000000000000000000000000000000000011111111111100000000000000000000111111111000110000000000000000000000000001111111111000000000000", "00000000000000000000000000000000000000000111111111110000000000000000000011111111000110000000000000000000000000111111111111100000000000", "000000000000000000000000000000000000000011111111110000000000000000000001111111100011000000000000000000000000111111111111110000000000", "000000000000000000000000000000000000000111111110000000000000000000000011111100000000000000000000000000000111111111111110000000000", "000000000000000000000000000000000000001111111100000000000000000000000111110000000000000000000000000000011111111111111000000000", "000000000000000000000000000000000000011111110000000000000000000000001111000000000000000000000000000001111111111111000000000", "000000000000000000000000000000000000111111000000000000000000000000111000000000000000000000000000001110000111111000000000", "00000000000000000000000000000000001111110000000000000000000000000000000000000000000000000000000000000001111000000000", "0000000000000000000000000000000001111100000000000000000000000000000000000000000000000000000000000000110000000010", "000000000000000000000000000000001110000000000000000000000000000000000000000000000000000000000000000000000000", "00000000000000000000000000000001100000000000000000000000000000000000000000000000000000000000000000000100", "0000000000000000000000000000011100000000000000000000000000000000000000000000000000000000000000001000", "00000000000000000000000000011100000000000000000000000000000000000000000000000000000000000000000", "000000000000000000000000001100000000000000000000000000000000000000000000000000000000000000", "0000000000000000000000000110000000000000000000000000000000000000000000000000000000000", "00000000000000000000000000000000000000000000000000000000000000000000000000000000", "000000000000000000000000000000000000000000000000000000000000000000000000000", "000000000000000000000000000000000000000000000000000000000000000000000", "0000000000000000000000000000000000000000000000000000000000000000", "0000000000000000001000000000000000000100000001010110000000", "0000000000000000100000000000000011110111111111110000", "0000000000000010000000111111111111111111111110", "0000000001111000001111111111111111111110", "0001111111100001111111111111111110", "0011111100111111111111111110", "0011111011111111111110", "0111111111111111", "111111111", "111111"];

// The eight planets in the cells of an Iridium's face: a plain ground, its lands, bands, craters and
// clouds rounded squares laid on the sphere.
const GLOBE=(()=>{const S=2.5,rad=Math.PI/180;
const mk=(r)=>()=>{r=r+0x6d2b79f5|0;let x=Math.imul(r^r>>>15,1|r);x=x+Math.imul(x^x>>>7,61|x)^x;return((x^x>>>14)>>>0)/4294967296};
const vn=(x,y,z)=>{const i=Math.floor(x),j=Math.floor(y),k=Math.floor(z);x-=i;y-=j;z-=k;const u=x*x*(3-2*x),v=y*y*(3-2*y),w=z*z*(3-2*z),a0=Math.imul(i,374761393),a1=a0+374761393|0,b0=Math.imul(j,668265263),b1=b0+668265263|0,c0=Math.imul(k,2147483647-1274126177),c1=c0+(2147483647-1274126177)|0;
 const p=ha(a0+b0+c0|0),q=ha(a0+b1+c0|0),r=ha(a0+b0+c1|0),s=ha(a0+b1+c1|0),e=p+(ha(a1+b0+c0|0)-p)*u,f=q+(ha(a1+b1+c0|0)-q)*u,g=r+(ha(a1+b0+c1|0)-r)*u,h=s+(ha(a1+b1+c1|0)-s)*u,m=e+(f-e)*v;return m+(g+(h-g)*v-m)*w};
const ha=(h)=>{h=Math.imul(h^h>>>13,1274126177);return((h^h>>>16)>>>0)/4294967296};
let fa,fo,fx,fy,fz; // the last place's unit vector: one place is asked of several times
const fbm=(la,lo,f,sd=0,sy=1)=>{if(la!==fa||lo!==fo){fa=la;fo=lo;const a=la*rad,b=lo*rad,c=Math.cos(a);fx=c*Math.cos(b);fy=Math.sin(a);fz=c*Math.sin(b)}let x=fx*f+sd,y=fy*f*sy+sd*1.7,z=fz*f-sd,s=0,m=.5;for(let i=0;i<4;i++){s+=m*vn(x+20,y+20,z+20);x*=2.03;y*=2.03;z*=2.03;m*=.5}return s/.9375};
const dist=(la,lo,a,b)=>Math.acos(Math.min(1,Math.sin(la*rad)*Math.sin(a*rad)+Math.cos(la*rad)*Math.cos(a*rad)*Math.cos((lo-b)*rad)))/rad;
const dl=(a,b)=>((a-b+540)%360+360)%360-180,box=(la,lo,a,b,c,d)=>la>a&&la<b&&lo>c&&lo<d,mix=(a,b,k)=>a.map((v,i)=>v+(b[i]-v)*k),cl=(v)=>Math.max(0,Math.min(1,v));
const at=(la,lo)=>{const r=Math.min(71,Math.max(0,Math.floor((90-la)/S))),R=LAND[r];return R[Math.floor((((lo+180)%360+360)%360)/360*R.length)%R.length]==="1"};
// each: g ground (lit, middle, limb), e its electrons' colour, air, night's hue, size, roll, pitch, spin (degrees a second), lon at first
const W={
mercury:{size:.82,e:[.62,.025,65],g:[[.8,.014,70],[.68,.016,65],[.54,.018,60]],air:null,nh:60,roll:-.03,pitch:.16,spin:1,lon:20,make(R){const cr=[];for(let i=0;i<64;i++){const big=i<14;cr.push([Math.asin(R()*2-1)/rad,R()*360-180,big?7+R()*6:3.2+R()*2.6,i<5])}
  return(la,lo,q)=>{const n=fbm(la,lo,3.2,3);let L=.6+.27*n+.05*(q-.5),a=.5+.4*q,C=.016,H=68;for(const[x,y,s,ray]of cr){if(Math.abs(la-x)>s*(ray?3.4:1.12))continue;const d=dist(la,lo,x,y);if(d<s*.72){L=.535+.05*q;a=.92}else if(d<s*1.12){L=.86+.04*q;a=.96;break}else if(ray&&d<s*3.4){const an=Math.atan2(la-x,dl(lo,y));if(Math.sin(an*7+x)>.55){L=.84;a=.62}}}return[L,C,H,a]}}},
venus:{size:.95,e:[.75,.125,72],g:[[.91,.075,86],[.82,.1,76],[.68,.11,62]],air:[.86,.1,80],nh:50,roll:.06,pitch:.1,spin:-2.4,lon:0,make(){return(la,lo,q)=>{const w=la+17*Math.cos(dl(lo,0)*rad*1.0)*(la>0?1:-1)*Math.cos(la*rad)+22*(fbm(la,lo,2.2,9,1.6)-.5),b=.5+.5*Math.sin(w*.2),n=fbm(la,lo,5,4,2.4);return[...mix([.76,.115,66],[.95,.05,92],cl(b*.72+n*.5-.1+.1*(q-.5))),.5+.4*q]}},cloud:(la,lo,q)=>{const v=fbm(la+7*Math.cos(lo*rad),lo,2.6,31,3)+.08*(q-.5);return v>.585?cl((v-.585)*7):0},cc:[.985,.022,95]},
earth:{size:.97,e:[.66,.15,245],g:[[.76,.1,232],[.645,.115,243],[.53,.115,250]],air:[.79,.1,235],nh:264,roll:-.38,pitch:.3,spin:2.2,lon:112,make(){return(la,lo,q,w,R)=>{if(at(la,lo)){const dry=box(la,lo,14,33,-17,60)||box(la,lo,-32,-18,118,146)||box(la,lo,35,47,55,108)||box(la,lo,24,38,-118,-100)||box(la,lo,-28,-17,13,25)||box(la,lo,-28,-18,-71,-67),ice=la<-62||la>74||box(la,lo,60,85,-56,-20),cold=Math.abs(la)>56,wet=Math.abs(la)<13;
  const f=ice?[.955+.03*q,.012,225,1]:dry?[.845+.05*q,.078+.012*q,82-10*q,1]:cold?[.8+.05*q,.055,158+14*q,1]:wet?[.7+.07*q,.115,152+8*q,1]:[.77+.075*q,.1,138+20*q,1];f.city=!ice&&!dry&&la<60&&la>-38&&R()<(la>20?.5:.26);return f}
  let near=0;for(const[a,b]of[[S,0],[-S,0],[0,w],[0,-w]])near+=at(la+a,lo+b);if(near)return[.8,.085,215,.5+.12*near];if(at(la+2*S,lo)||at(la-2*S,lo)||at(la,lo+2*w)||at(la,lo-2*w))return[.74,.09,228,.32+.2*q];return q<.13?[.8,.07,232,.1+.12*R()]:null}},cloud:(la,lo,q)=>{const v=fbm(la,lo,3.1,57,2.1)+.1*(q-.5)+.03*Math.cos(la*rad*6);return Math.abs(la)<80&&v>.6?cl((v-.6)*8):0},cc:[.99,.006,230],night:[.88,.12,82]},
mars:{size:.87,e:[.65,.16,40],g:[[.78,.1,50],[.66,.125,42],[.51,.115,35]],air:[.82,.07,45],nh:28,roll:-.42,pitch:.12,spin:2.1,lon:-82,make(){return(la,lo,q)=>{const n=fbm(la,lo,2.4,12),m=fbm(la,lo,6,77);if(la>79-5*m||la<-77+7*m)return[.965+.02*q,.012,60,1];
  const val=-8+4*Math.sin(lo*.13)+(m-.5)*5;if(lo>-98&&lo<-34&&Math.abs(la-val)<(lo>-72&&lo<-52?4.2:2.3))return[.43+.04*q,.085,30,1];
  for(const[a,b,s]of[[18.6,-134,8],[11,-104,4.6],[1,-113,4.6],[-9,-121,4.6]]){const d=dist(la,lo,a,b);if(d<s*.34)return[.52,.1,34,1];if(d<s)return[.83+.03*q,.085,56,.95]}
  const dark=n>.545&&la<38||dist(la,lo,8,70)<13+8*m;if(dark)return[.54+.06*q+.05*(m-.5),.075,36,.85];return m>.53?[.8+.05*q,.095,56,.45+.4*q]:q<.6?[.71+.05*q,.125,45,.35+.4*q]:null}},cloud:(la,lo,q)=>{const v=fbm(la,lo,4,91,2.6);return v>.665?cl((v-.665)*6)*.6:0},cc:[.95,.03,60]},
jupiter:{size:1.13,e:[.7,.115,55],g:[[.91,.045,78],[.82,.065,68],[.65,.075,55]],air:[.88,.06,70],nh:45,roll:-.055,pitch:-.36,spin:3.6,lon:74,make(){const Z=[[90,.68,.045,60],[62,.75,.05,65],[47,.86,.045,76],[39,.7,.075,58],[31,.92,.035,82],[22,.63,.1,48],[12,.7,.09,54],[7,.95,.028,86],[-6,.9,.045,78],[-8,.6,.105,44],[-19,.68,.095,50],[-24,.93,.032,82],[-36,.75,.07,60],[-42,.87,.04,76],[-52,.73,.055,62],[-66,.66,.045,60]];
  return(la,lo,q)=>{const n=fbm(la,lo,3.4,21,3.4),m=fbm(la,lo,9,45,2.2),dx=dl(lo,48)*Math.cos(la*rad)/18.5,dy=(la+22)/10,e=Math.hypot(dx,dy);if(e<.42)return[.5+.03*q,.17,30,1];if(e<.68)return[.57+.03*q,.175,32,1];if(e<.9)return[.66+.03*q,.15,37,1];if(e<1.22)return[.95,.03,80,1];
  const y=la+(n-.5)*10+(m-.5)*6;let b=Z[0];for(const z of Z)if(y<z[0])b=z;const o=Math.abs(la+34)<2.6&&Math.abs((((lo+7)%24)+24)%24-12)<3.4;if(o)return[.97,.018,85,1];return[b[1]+.07*(m-.5)+.03*(q-.5),b[2]+.012*(q-.5),b[3],.9]}},whole:[-22,13.5],wave:[.19,.5]},
saturn:{size:.86,e:[.79,.12,84],g:[[.93,.06,90],[.86,.08,84],[.7,.085,74]],air:[.9,.07,85],nh:62,roll:-.34,pitch:.42,spin:3.4,lon:0,make(){return(la,lo,q)=>{const n=fbm(la,lo,2.6,8,3),y=la+(n-.5)*5,hex=78+1.4*Math.cos(lo*rad*6);if(la>hex)return[.66+.03*q,.07,78,.9];if(la>hex-3)return[.9,.05,90,.9];const b=.5+.3*Math.sin(y*.24)+.2*Math.sin(y*.57+1);return[...mix([.78,.095,76],[.95,.05,92],cl(b+.12*(q-.5))),.62+.2*q]}},wave:[.2,.35]},
uranus:{size:1.03,e:[.74,.1,198],g:[[.93,.045,200],[.86,.065,204],[.72,.075,212]],air:[.9,.06,200],nh:228,roll:-1.32,pitch:.5,spin:2.6,lon:0,make(){return(la,lo,q)=>{const n=fbm(la,lo,2.4,15,3);if(la>62)return[.965,.025,195,.35+.35*q];const b=.5+.5*Math.sin((la+(n-.5)*8)*.17);if(q<.5+.24*b)return[...mix([.82,.075,208],[.95,.04,196],b),.3+.35*q];return null}},cloud:(la,lo,q)=>{const v=fbm(la,lo,3.4,66,5);return v>.66?cl((v-.66)*7)*.9:0},cc:[.99,.012,200]},
neptune:{size:1.01,e:[.63,.17,262],g:[[.7,.13,258],[.56,.16,264],[.41,.15,270]],air:[.72,.13,258],nh:276,roll:-.46,pitch:-.3,spin:3,lon:12,make(){return(la,lo,q)=>{const n=fbm(la,lo,2.8,33,3.6),dx=dl(lo,20)*Math.cos(la*rad)/14.5,dy=(la+20)/7.6,e=Math.hypot(dx,dy);if(e<.92)return[.36+.03*q,.13,272,.95];if(e<1.2)return[.68,.13,256,.75];if(dy<-1.05&&dy>-1.75&&Math.abs(dx+.12)<.95)return[.97,.02,250,.95];const b=.5+.5*Math.sin((la+(n-.5)*14)*.2);return q<.62?[...mix([.49,.165,268],[.7,.125,250],b),.35+.4*q]:null}},cloud:(la,lo,q)=>{const v=fbm(la,lo,3.1,83,7)+.05*(q-.5);return v>.65?cl((v-.65)*9):0},cc:[.985,.014,245]}};
const built={},GR=LAND.map(r=>r.length);
const build=(n)=>built[n]??=(()=>{const w=W[n],R=mk(4242),f=w.make(R),cells=[],clouds=[];GR.forEach((m,r)=>{const la=90-S*(r+.5),d=360/m;for(let c=0;c<m;c++){const lo=-180+d*(c+.5),q=R(),k=f(la,lo,q,d,R);if(k)cells.push({la,lo,w:d,q,f:k,city:k.city});const v=w.cloud?.(la,lo,q);if(v)clouds.push({la,lo,w:d,q,v})}});return{...w,cells,clouds}})();
return{spec:(n)=>W[n],build,rows:GR,size:(n)=>W[n].size,names:Object.keys(W)}})();
const clamp=(v)=>v<0?0:v>1?1:v;
const rgb=(L,C,h)=>{const a=C*Math.cos(h*Math.PI/180),b=C*Math.sin(h*Math.PI/180),l=(L+.3963377774*a+.2158037573*b)**3,m=(L-.1055613458*a-.0638541728*b)**3,s=(L-.0894841775*a-1.291485548*b)**3,g=(v)=>clamp(v<=.0031308?12.92*v:1.055*v**(1/2.4)-.055);
 return[g(4.0767416621*l-3.3077115913*m+.2309699292*s),g(-1.2684380046*l+2.6097574011*m-.3413193965*s),g(-.0041960863*l-.7034186147*m+1.707614701*s)]};
const seed=(r)=>()=>{r=r+0x6d2b79f5|0;let x=Math.imul(r^r>>>15,1|r);x=x+Math.imul(x^x>>>7,61|x)^x;return((x^x>>>14)>>>0)/4294967296};
const VS=`#version 300 es
precision highp float;uniform vec2 view;uniform vec3 at;out vec2 p;void main(){vec2 q=vec2(gl_VertexID&1,gl_VertexID>>1)*2.-1.;p=q*1.1;vec2 s=at.xy+p*vec2(1,-1)*at.z;gl_Position=vec4(s/view*vec2(2,-2)+vec2(-1,1),0,1);}`;
const FS=`#version 300 es
precision highp float;precision highp int;in vec2 p;out vec4 o;
uniform float px,rows[72],lons[72],l2,night,air,glow,blur;uniform vec4 rot;uniform vec3 g0,g1,g2,ac,cc,n0,n1,n2,nc;uniform vec4 shade;uniform sampler2D land,sky;
const vec2 L=vec2(-.52,.6);const float D=57.29578;
vec4 over(vec4 d,vec3 c,float a){return vec4(c*a+d.rgb*(1.-a),a+d.a*(1.-a));}
// where p lies between two circles, as a canvas radial gradient's
float rg(vec2 q,vec2 c0,float r0,vec2 c1,float r1){vec2 d=c1-c0,e=q-c0;float r=r1-r0,a=dot(d,d)-r*r,b=dot(e,d)+r0*r,c=dot(e,e)-r0*r0;return clamp((b-sqrt(max(0.,b*b-a*c)))/a,0.,1.);}
vec3 ball(vec2 q){float z=sqrt(max(0.,1.-dot(q,q)));vec2 a=vec2(q.x*rot.z+q.y*rot.w,-q.x*rot.w+q.y*rot.z);return vec3(a.x,a.y*rot.x+z*rot.y,-a.y*rot.y+z*rot.x);}
struct C{ivec2 i;vec2 e;vec2 h;float cs;vec3 s;};
C cell(vec3 s,float lon,bool own){C c;float la=asin(clamp(s.y,-1.,1.))*D;int r=clamp(int(floor((90.-la)/2.5)),0,71);float n=rows[r],lr=90.-2.5*(float(r)+.5);float lo=atan(s.x,s.z)*D+lon+(own?lons[r]:0.);float u=fract((lo+180.)/360.)*n,k=floor(u);
 c.i=ivec2(int(min(k,n-1.)),r);c.cs=sqrt(max(0.,1.-s.y*s.y));c.e=vec2((u-k-.5)*360./n*c.cs,la-lr);c.h=vec2(180./n*c.cs,1.25);c.s=s;return c;}
// how much of the pixel the cell's rounded square covers
float box(C c,float g,vec3 dx,vec3 dy){vec2 h=c.h*(1.-2.*g);float rd=.56*min(h.x,h.y);vec2 q=abs(c.e)-h+rd;float d=length(max(q,0.))+min(max(q.x,q.y),0.)-rd;
 vec2 n=q.x>0.&&q.y>0.?normalize(q):q.x>q.y?vec2(1,0):vec2(0,1);n*=sign(c.e+1e-6);float k=max(c.cs,.001);vec3 E=vec3(c.s.z,0,-c.s.x)/k,N=vec3(-c.s.y*c.s.x/k,k,-c.s.y*c.s.z/k),v=E*n.x+N*n.y;
 float w=max(length(vec2(dot(dx,v),dot(dy,v)))*D,.02);return clamp(.5-d/w,0.,1.)*clamp(1.6*min(h.x,h.y)/w,0.,1.);}
void main(){float r=length(p);o=vec4(0);float in_=clamp(.5+(1.-r)/px,0.,1.);
 if(air>0.&&r>.985){float t=clamp((r-.985)/.1,0.,1.);o=over(o,ac,t<.35?mix(glow,glow*.33,t/.35):glow*.33*(1.-(t-.35)/.65));}
 if(in_<=0.)return;vec2 q=r>.9995?p*.9995/r:p;vec3 s=ball(q),dx=dFdx(s),dy=dFdy(s);float z=sqrt(1.-dot(q,q)),fr=smoothstep(.0,.05,z);
 float t=rg(q,L*.55,.05,vec2(0),1.05);vec4 c=vec4(t<.55?mix(g0,g1,t/.55):mix(g1,g2,(t-.55)/.45),1);
 C k=cell(s,0.,true);vec4 f=texelFetch(land,k.i,0);
 // spun fast, the cells smear along their row instead of flickering
 if(blur>1.){vec3 a=vec3(0);for(int i=0;i<6;i++){C b=cell(s,blur*(float(i)/5.-.5),true);vec4 e=texelFetch(land,b.i,0);a+=mix(c.rgb,e.rgb,e.a*box(b,.09,dx,dy)*fr);}c=vec4(a/6.,1);}
 else if(f.a>0.)c=over(c,f.rgb,f.a*box(k,.09,dx,dy)*fr);
 vec2 q2=q-vec2(.013,-.017);if(dot(q2,q2)<1.){C m=cell(ball(q2),l2,false);float v=texelFetch(sky,m.i,0).r;if(v>.2)c=over(c,n0,.15*box(m,.04,dx,dy)*fr);}
 C m=cell(s,l2,false);float v=texelFetch(sky,m.i,0).r;if(v>0.)c=over(c,cc,(.4+.5*v)*box(m,.07,dx,dy)*fr);
 if(shade.w>0.){vec2 e=vec2(q.x*shade.x-q.y*shade.y,-(q.x*shade.y+q.y*shade.x));e.y+=.1;vec2 ab=vec2(1.42,.53);float n=length(e/ab),dd=(n-1.)*n/max(length(e/ab/ab),.001);if(e.y>0.)c=over(c,shade.www*vec3(.42,.28,.1),.3*clamp((.045-abs(dd))/px+.5,0.,1.));}
 t=rg(q,L*.62,.72,L*.42,1.62);float a=t<.34?.2*t/.34:t<.62?mix(.2,.64,(t-.34)/.28):mix(.64,.9,(t-.62)/.38);c=over(c,t<.34?n0:t<.62?mix(n0,n1,(t-.34)/.28):mix(n1,n2,(t-.62)/.38),a);
 if(night>0.){vec4 y=texelFetch(sky,k.i,0);float d=q.x*L.x+q.y*L.y+z*.61;if(y.g>.5&&d<.3)c=over(c,nc,min(1.,(.3-d)*3.)*(.55+.45*y.b)*box(k,.27-.05*y.b,dx,dy)*fr);}
 c=over(c,vec3(1),.22*(1.-clamp(length(q-L*.6)/.75,0.,1.)));if(air>0.)c=over(c,ac,.42*clamp((r-.9)*10.,0.,1.));
 o=c*in_+o*(1.-in_);}`;
const VT=`#version 300 es
precision highp float;uniform vec2 view;layout(location=0)in vec4 a;layout(location=1)in vec4 c;layout(location=2)in vec2 b;out vec2 p;out vec4 col;flat out vec2 px;void main(){vec2 q=vec2(gl_VertexID&1,gl_VertexID>>1)*2.-1.;px=vec2(length(a.zw),length(b));p=q*(1.+1./max(px,vec2(.5)));vec2 x=a.xy+a.zw*p.x+b*p.y;col=c;gl_Position=vec4(x/view*vec2(2,-2)+vec2(-1,1),0,1);}`;
const FT=`#version 300 es
precision highp float;in vec2 p;in vec4 col;flat in vec2 px;out vec4 o;uniform float dpr;void main(){float r=.52*min(px.x,px.y);vec2 q=abs(p)*px-px+r;float d=length(max(q,0.))+min(max(q.x,q.y),0.)-r,a=clamp(.5-d*dpr,0.,1.)*col.a;vec3 c=mix(col.rgb,vec3(1),.16*smoothstep(-2.2,-.4,d)*step(3.,px.y));o=vec4(c*a,a);}`;
const VD=`#version 300 es
precision highp float;uniform vec2 view;uniform vec3 at,c;uniform vec4 dome;out vec2 p;void main(){vec2 q=vec2(gl_VertexID&1,gl_VertexID>>1)*2.-1.;p=c.xy*dome.z+q*(dome.w+.08);vec2 s=at.xy+p*vec2(1,-1)*at.z;gl_Position=vec4(s/view*vec2(2,-2)+vec2(-1,1),0,1);}`;
// The face a planet wears: a skin of its own over it (dome: the half angle it covers, how far it stands
// out, its ball's middle and radius), small as it is put on, then over the whole planet. The picture is
// swollen at its middle as a convex mirror has it, a pug's nose; it shines on top; its far edge thins
// out into the planet behind.
const FD=`#version 300 es
precision highp float;in vec2 p;out vec4 o;uniform vec3 c,up;uniform vec4 dome;uniform vec2 nose;uniform float px;uniform sampler2D pic;
const vec3 L=normalize(vec3(-.52,.6,.61));
void main(){o=vec4(0);vec3 C=c*dome.z;float b=dome.w;vec2 d=p-C.xy;float r2=dot(p,p),l=length(d),zp=r2<1.?sqrt(1.-r2):-9.,edge=clamp(.5+(b-l)/px,0.,1.);
 vec3 n=vec3(d,sqrt(max(0.,b*b-l*l)))/b,s=C+n*b;float f=acos(clamp(dot(normalize(s),c),-1.,1.)),big=smoothstep(.5,1.2,dome.x);
 if(edge<=0.||s.z<zp-2e-3)return;
 float w=px/max(.15,n.z)*1.2,a=edge*mix(clamp(.5+(dome.x-f)/w,0.,1.),1.-smoothstep(dome.x*.8,dome.x,f),big);if(a<=0.)return;
 // The picture covers the half one looks at, the other half its mirror: no seam, no stretched rim.
 float t=f/min(dome.x,1.5708),q=t>1.?max(2.-t,0.):t;q=mix(q,sin(q*1.5708),.7*big);vec3 R=cross(up,c),m=n-c*dot(n,c);vec2 v=vec2(dot(m,R),dot(m,up));v=length(v)>1e-4?normalize(v):vec2(0);
 vec2 u=v*q*mix(1.,.76+.24*q*q,clamp(dome.y*8.,0.,1.))-nose*(1.-q*q)*.5;
 vec3 e=textureGrad(pic,clamp(u*.49*vec2(1,-1)+.5,0.,1.),vec2(w*.4,0),vec2(0,w*.4)).rgb;
 float lit=dot(n,L);e*=mix(.58,1.,clamp(lit*.75+.4,0.,1.));
 // its middle stands out of it: lighter on the lit side, a soft shade under
 float k=exp(-dot(u,u)*9.)*dome.y*3.;e*=1.+k*dot(normalize(u+1e-4),vec2(-.6,.7))*min(1.,length(u)*5.)*.55;
 float sp=pow(max(dot(n,normalize(L+vec3(0,0,1))),0.),70.)*.5+pow(max(dot(n,normalize(L*1.5+vec3(0,0,1))),0.),9.)*.06;e+=sp*clamp(dome.y*8.,0.,1.);
 e=mix(e,e*vec3(.5,.55,.75),smoothstep(.45,1.,1.-n.z)*.55);o=vec4(e*a,a);}`;

// A face worn: how much of the planet it covers (its half angle), how far its middle stands out.
const WHOLE = 4, NOSE = 0.2;
const TAU = Math.PI * 2, RAD = Math.PI / 180;
// Rows of Saturn's own ring: [how far out, how full].
const SATURN = [[1.24, 0.7], [1.36, 0.86], [1.48, 0.92], [1.6, 0.88], [1.81, 0.8]];

/** A planet's drawing on `canvas`: one draw for the sphere (each pixel finds its cell in a small table
 *  of colours), one for the tiles before it and one for those behind, one a face stuck on.
 *  Null where there is no WebGL 2. `say` tells the page what it did. */
export function planet(canvas, say = () => {}) {
  const gl = canvas.getContext("webgl2", { alpha: true, premultipliedAlpha: true, antialias: false, depth: false, stencil: false, powerPreference: "low-power" });
  if (!gl) return null;
  const prog=(v,f)=>{const P=gl.createProgram();for(const[t,s]of[[gl.VERTEX_SHADER,v],[gl.FRAGMENT_SHADER,f]]){const h=gl.createShader(t);gl.shaderSource(h,s);gl.compileShader(h);gl.attachShader(P,h)}gl.linkProgram(P);if(!gl.getProgramParameter(P,gl.LINK_STATUS))throw Error(gl.getProgramInfoLog(P)+[...gl.getAttachedShaders(P)].map(h=>gl.getShaderInfoLog(h)));const u={};return{P,u:(n)=>u[n]??=gl.getUniformLocation(P,n)}};
 const A=prog(VS,FS),B=prog(VT,FT),F=prog(VD,FD),none=gl.createVertexArray(),va=gl.createVertexArray(),buf=gl.createBuffer();gl.bindVertexArray(va);gl.bindBuffer(gl.ARRAY_BUFFER,buf);[[0,4,0],[1,4,16],[2,2,32]].forEach(([i,n,o])=>{gl.enableVertexAttribArray(i);gl.vertexAttribPointer(i,n,gl.FLOAT,false,40,o);gl.vertexAttribDivisor(i,1)});
 const tex=(w,h,d,lin)=>{const t=gl.createTexture();gl.bindTexture(gl.TEXTURE_2D,t);d instanceof Uint8Array?gl.texImage2D(gl.TEXTURE_2D,0,gl.RGBA8,w,h,0,gl.RGBA,gl.UNSIGNED_BYTE,d):gl.texImage2D(gl.TEXTURE_2D,0,gl.RGBA8,gl.RGBA,gl.UNSIGNED_BYTE,d);const f=lin?gl.LINEAR:gl.NEAREST;gl.texParameteri(gl.TEXTURE_2D,gl.TEXTURE_MAG_FILTER,f);gl.texParameteri(gl.TEXTURE_2D,gl.TEXTURE_MIN_FILTER,lin?gl.LINEAR_MIPMAP_LINEAR:f);gl.texParameteri(gl.TEXTURE_2D,gl.TEXTURE_WRAP_S,gl.CLAMP_TO_EDGE);gl.texParameteri(gl.TEXTURE_2D,gl.TEXTURE_WRAP_T,gl.CLAMP_TO_EDGE);if(lin)gl.generateMipmap(gl.TEXTURE_2D);return t};

  gl.enable(gl.BLEND);
  gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA);

  // --- a planet's tables, made once ---
  const made = {};
  const make = (n) => (made[n] ??= (() => {
    const P = GLOBE.build(n), a = new Uint8Array(144 * 72 * 4), b = new Uint8Array(144 * 72 * 4);
    const at = (k) => (Math.round((90 - k.la) / 2.5 - 0.5) * 144 + Math.round((k.lo + 180) / k.w - 0.5)) * 4;
    for (const k of P.cells) {
      const i = at(k), c = rgb(k.f[0], k.f[1], k.f[2]);
      a.set([c[0] * 255, c[1] * 255, c[2] * 255, clamp(k.f[3]) * 255], i);
      b[i + 1] = k.city ? 255 : 0;
      b[i + 2] = k.q * 255;
    }
    for (const k of P.clouds) b[at(k)] = Math.max(1, k.v * 255);
    const night = (l, c) => rgb(l, c, P.nh);
    return { P, a: tex(144, 72, a), b: tex(144, 72, b), g: P.g.map((c) => rgb(...c)), air: P.air && rgb(...P.air), cc: P.cc ? rgb(...P.cc) : [1, 1, 1], n: [night(0.3, 0.06), night(0.25, 0.06), night(0.19, 0.05)], city: P.night ? rgb(...P.night) : null };
  })());

  // --- how it stands ---
  let W = 1, H = 1, dpr = 1, dark = false, still = false, places = {}, goal = null, move = { rx: 0, ry: 0 };
  let cur = "", on = true;
  // The planets ride a wheel that turns one way, against the clock (kumo, 2026-12-23): the one there goes over to the
  // left and down, the next comes up at the right, a quarter of it apart. Where it is, how fast, who sits where on it.
  const wheel = { at: 0, v: 0, to: 0, seats: new Map() };
  // The hand's: how far each is turned past its own pace (degrees; loops of the belt), its speed; nod, the
  // planet's lean under a hand, sprung back.
  const ball = { a: 0, v: 0 }, belt = { a: 0, v: 0 }, nod = { a: 0, v: 0 };
  let held = null; // {what, x, y, t0, t, was, trail, moved}
  const stuck = []; // the faces planets wear, one each: {key, on, dir, up, tex, s, h, j, j2 and their speeds, at}

  // --- the tiles round it ---
  // Saturn's own ring: where each lies along its ellipse, measured once a size.
  const paths = {};
  const lay = ({ rx, ry, u }) => (paths[rx] ??= SATURN.map(([d, full], j) => {
    const R = seed(77 + j * 13 + Math.round(rx)), X = rx * d, Y = ry * d, N = 512, P = new Float32Array(N * 4 + 4);
    let L = 0, qx = 0, qy = 0;
    for (let i = 0; i <= N; i++) {
      const b = (i / N) * TAU, x = Math.cos(b) * X, y = Math.sin(b) * Y;
      if (i) L += Math.hypot(x - qx, y - qy);
      P.set([x, y, L, b], i * 4);
      ((qx = x), (qy = y));
    }
    const T = [];
    for (let i = 0, n = Math.round(L / (u * 1.14)); i < n; i++) {
      const w = 0.5 + 0.5 * Math.sin((i / n) * 25.133 + j * 0.9);
      if (R() <= full + 0.3 * (w - 0.5)) T.push({ i: i / n, q: R(), au: R(), m: 0, c: [] });
    }
    return { P, L, T, X, N };
  }));
  // Asked of each tile at each frame: found by numbers, no words made for it.
  const gold = (k) => (k.c[+dark] ??= rgb((dark ? 0.6 : 0.8) + 0.12 * k.au, 0.07 + 0.02 * k.q, 84 - 12 * k.au));
  // A planet's electrons: its one colour, over the ball a little lighter, or they are lost on it.
  const hues = {};
  const hue = (n, over, hot) => ((hues[n] ??= [])[Math.round(hot * 8) * 4 + (over ? 2 : 0) + (dark ? 1 : 0)] ??= (([l, c, h]) => rgb(l + (dark ? 0.02 : -0.02) + (over ? 0.1 : 0) + 0.12 * hot, c, h))(GLOBE.spec(n).e));
  // All that goes round it, the innermost first.
  const ringsOf = (n, p) => (n === "saturn" ? [{ rx: p.r, ry: p.r * 0.41, tilt: p.tilt, u: Math.max(5, p.r * 0.056), rows: true }, ...p.rings] : p.rings);
  const shadow = rgb(0.3, 0.05, 255);
  // Those behind it and those before it, ten numbers each, written where the last frame's were: in lists made
  // anew each frame they were 6 MB a second for the page to clear up (measured, 2026-12-23).
  const back = { at: new Float32Array(10 * 600), n: 0 }, front = { at: new Float32Array(10 * 600), n: 0 };
  const tile = (to, x, y, ux, uy, r, g, b, al, vx, vy) => {
    if (to.n + 10 > to.at.length) {
      const more = new Float32Array(to.at.length * 2);
      more.set(to.at);
      to.at = more;
    }
    const a = to.at, i = to.n;
    ((a[i] = x), (a[i + 1] = y), (a[i + 2] = ux), (a[i + 3] = uy), (a[i + 4] = r), (a[i + 5] = g), (a[i + 6] = b), (a[i + 7] = al), (a[i + 8] = vx), (a[i + 9] = vy));
    to.n = i + 10;
  };
  const put = (to, over, x, y, ux, uy, vx, vy, c, al) => {
    if (over) tile(to, x + vx * 0.2 + ux * 0.1, y + Math.abs(vy) * 0.55 + 0.5, ux, uy, shadow[0], shadow[1], shadow[2], 0.22 * al, vx, vy);
    tile(to, x, y, ux, uy, c[0], c[1], c[2], al, vx, vy);
  };
  // Loops a second they go by themselves.
  const PACE = 0.051;
  const tilesOf = (n, p, cx, cy, wall, sweep, speed) => {
    back.n = front.n = 0;
    for (const g of ringsOf(n, p)) {
      const { rx, u, tilt } = g, ct = Math.cos(tilt), st = Math.sin(tilt);
      // The light going round (the update's page).
      const lit = (b) => (sweep ? Math.max(0, 1 - (TAU - ((((b - wall * 1.9) % TAU) + TAU) % TAU)) / 2.2) : 0);
      if (g.rows) {
        for (const { P, L, T, X, N } of lay(g)) {
          // Spun fast, a tile is drawn out along its way.
          const turn = (wall * 0.0165 * rx) / X + belt.a, long = 1 + Math.min(1.6, (Math.abs(speed) * L * 0.012) / u);
          for (const k of T) {
            const s = ((((k.i + turn) % 1) + 1) % 1) * L;
            let m = k.m;
            if (Math.abs(P[m * 4 + 2] - s) > L * 0.05) m = Math.min(N - 1, Math.floor((s / L) * N));
            while (m < N - 1 && P[m * 4 + 6] < s) m++;
            while (m > 0 && P[m * 4 + 2] > s) m--;
            k.m = m;
            const i = m * 4, f = (s - P[i + 2]) / (P[i + 6] - P[i + 2] || 1), dx = P[i + 4] - P[i], dy = P[i + 5] - P[i + 1];
            const x = P[i] + dx * f, y = P[i + 1] + dy * f, b = P[i + 3] + (P[i + 7] - P[i + 3]) * f, a = Math.atan2(dy, dx) + tilt, near = Math.sin(b), hot = lit(b);
            const X_ = x * ct - y * st, Y_ = x * st + y * ct, over = near > 0 && X_ * X_ + Y_ * Y_ < p.r * p.r, e = (u / 2) * (0.8 + 0.2 * near) * (1 + 0.1 * hot), c = Math.cos(a) * e, d = Math.sin(a) * e;
            put(near > 0 ? front : back, over, cx + X_, cy + Y_, c * long, d * long, -d, c, gold(k), Math.min(1, ((0.6 + 0.3 * k.q) * (near > 0 ? 1 : 0.7) + hot * 0.4) / Math.sqrt(long)));
          }
        }
        continue;
      }
      // A shell: a circle leant to us (`open`: the sine of how far), the tiles on it facing out from the
      // planet as its own do. The tail lies where an electron has been: the other way as it is spun back,
      // longer the faster.
      const { n: count, open, spin } = g, deep = Math.sqrt(1 - open * open), step = (u * 1.07) / rx, tail = Math.min(count < 3 ? 12 : 8, Math.floor(((TAU / count) * 0.74) / step));
      const turn = (wall * PACE + belt.a) * spin, pace = PACE + speed, trail = Math.max(-1, Math.min(1, pace / 0.03)) * (1 + Math.min(1, Math.abs(speed) * 0.5));
      for (let i = 0; i < count; i++) {
        const a0 = ((((i / count + turn) % 1) + 1) % 1) * TAU;
        for (let j = 0; j <= tail; j++) {
          const w = j / (tail + 1), a = a0 - (j ? (j * step + step * 0.2) * trail : 0), ca = Math.cos(a), sa = Math.sin(a), near = sa * deep, sg = near > 0 ? 1 : -1;
          const X = ca * rx, Y = sa * open * rx, hot = lit(a), size = (u / 2) * (count < 3 ? 1.25 : 1) * (0.98 + 0.16 * near) * (j ? 0.8 * (1 - w) ** 0.85 + 0.06 : 1) * (1 + 0.2 * hot);
          // The way it faces (out, and a little to us), the way it goes, and across.
          let nx = sg * 0.9 * ca, ny = sg * 0.9 * sa * open, nz = sg * 0.9 * near + 0.42;
          const nl = Math.sqrt(nx * nx + ny * ny + nz * nz);
          ((nx /= nl), (ny /= nl), (nz /= nl));
          const k = -sa * nx + ca * open * ny + ca * deep * nz;
          let ux = -sa - k * nx, uy = ca * open - k * ny, uz = ca * deep - k * nz;
          const ul = Math.sqrt(ux * ux + uy * uy + uz * uz);
          ((ux /= ul), (uy /= ul), (uz /= ul));
          const vx = ny * uz - nz * uy, vy = nz * ux - nx * uz, x = X * ct - Y * st, y = X * st + Y * ct, over = near > 0 && x * x + y * y < p.r * p.r;
          put(near > 0 ? front : back, over, cx + x, cy + y, (ux * ct - uy * st) * size, (ux * st + uy * ct) * size, (vx * ct - vy * st) * size, (vx * st + vy * ct) * size, hue(n, over, hot), (near > 0 ? 1 : 0.72) * (j ? 0.95 * (1 - w) ** 1.2 : 1));
        }
      }
    }
  };
  const tiles = ({ at, n }) => {
    if (!n) return;
    gl.useProgram(B.P);
    gl.bindVertexArray(va);
    gl.uniform2f(B.u("view"), W, H);
    gl.uniform1f(B.u("dpr"), dpr);
    gl.bindBuffer(gl.ARRAY_BUFFER, buf);
    gl.bufferData(gl.ARRAY_BUFFER, at, gl.DYNAMIC_DRAW, 0, n);
    gl.drawArraysInstanced(gl.TRIANGLE_STRIP, 0, 4, n / 10);
  };

  // --- the sphere ---
  const lons = new Float32Array(72);
  const begun = {}; // since when each turns
  const turned = (n, wall) => ((P) => P.lon - (still ? 0 : ((wall - (begun[n] ?? wall)) * P.spin) % 360) - ball.a)(GLOBE.spec(n)); // the longitude facing us
  const wrap = (d) => ((((d + 180) % 360) + 360) % 360) - 180;
  const sphere = (n, p, cx, cy, wall, blur) => {
    const m = make(n), P = m.P, f = (k, v) => gl.uniform3fv(A.u(k), v), lc = turned(n, wall), lean = P.pitch + nod.a;
    for (let r = 0; r < 72; r++) {
      const la = 90 - 2.5 * (r + 0.5), calm = P.whole && Math.abs(la - P.whole[0]) < P.whole[1]; // Jupiter's spot: its rows go round together, or it is torn
      lons[r] = wrap(lc - (P.wave && !calm ? (P.wave[1] * Math.sin(la * P.wave[0]) * wall * 2) % 360 : 0));
    }
    gl.useProgram(A.P);
    gl.bindVertexArray(none);
    gl.uniform2f(A.u("view"), W, H);
    gl.uniform3f(A.u("at"), cx, cy, p.r);
    gl.uniform1f(A.u("px"), 1 / (p.r * dpr));
    gl.uniform1fv(A.u("rows"), GLOBE.rows);
    gl.uniform1fv(A.u("lons"), lons);
    gl.uniform1f(A.u("l2"), wrap(lc - ((wall * 1.1) % 360)));
    gl.uniform1f(A.u("blur"), Math.min(40, Math.abs(blur)));
    gl.uniform4f(A.u("rot"), Math.cos(lean), Math.sin(lean), Math.cos(P.roll), Math.sin(P.roll));
    (f("g0", m.g[0]), f("g1", m.g[1]), f("g2", m.g[2]), f("ac", m.air ?? [0, 0, 0]), f("cc", m.cc), f("n0", m.n[0]), f("n1", m.n[1]), f("n2", m.n[2]), f("nc", m.city ?? [0, 0, 0]));
    gl.uniform1f(A.u("night"), m.city ? 1 : 0);
    gl.uniform1f(A.u("air"), m.air ? 1 : 0);
    gl.uniform1f(A.u("glow"), dark ? 0.5 : 0.28);
    const sat = n === "saturn";
    gl.uniform4f(A.u("shade"), Math.cos(sat ? p.tilt : 0), Math.sin(sat ? p.tilt : 0), 0, sat ? 1 : 0);
    gl.activeTexture(gl.TEXTURE0);
    gl.bindTexture(gl.TEXTURE_2D, m.a);
    gl.uniform1i(A.u("land"), 0);
    gl.activeTexture(gl.TEXTURE1);
    gl.bindTexture(gl.TEXTURE_2D, m.b);
    gl.uniform1i(A.u("sky"), 1);
    gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
  };

  // --- the face it wears ---
  // A vector of the planet's own frame (as it stands at longitude 0) seen from here, and back.
  const seen = (v, P, lc) => {
    const a = -lc * RAD, x = v[0] * Math.cos(a) + v[2] * Math.sin(a), z = -v[0] * Math.sin(a) + v[2] * Math.cos(a), l = P.pitch + nod.a, y1 = v[1] * Math.cos(l) - z * Math.sin(l), z1 = v[1] * Math.sin(l) + z * Math.cos(l), cr = Math.cos(P.roll), sr = Math.sin(P.roll);
    return [x * cr - y1 * sr, x * sr + y1 * cr, z1];
  };
  const own = (v, P, lc) => {
    const cr = Math.cos(P.roll), sr = Math.sin(P.roll), x = v[0] * cr + v[1] * sr, y1 = -v[0] * sr + v[1] * cr, l = P.pitch + nod.a, y = y1 * Math.cos(l) + v[2] * Math.sin(l), z = -y1 * Math.sin(l) + v[2] * Math.cos(l), a = lc * RAD;
    return [x * Math.cos(a) + z * Math.sin(a), y, -x * Math.sin(a) + z * Math.cos(a)];
  };
  // The skin a face makes: the half angle s it covers, how far its middle stands out h.
  const dome = (k) => {
    const s = Math.max(0.05, k.s), h = Math.max(0.004, k.h), c = Math.cos(Math.min(Math.PI, s)), o = ((1 + h) ** 2 - 1) / (2 * (1 + h - c));
    return { s, h, o, b: 1 + h - o };
  };
  const faces = (n, p, cx, cy, wall) => {
    const k = stuck.find((k) => k.on === n);
    if (!k) return;
    const P = GLOBE.spec(n), lc = turned(n, wall), d = dome(k);
    gl.useProgram(F.P);
    gl.bindVertexArray(none);
    gl.uniform2f(F.u("view"), W, H);
    gl.uniform3f(F.u("at"), cx, cy, p.r);
    gl.uniform1f(F.u("px"), 1 / (p.r * dpr));
    // It spreads from where it was put to the middle of what is seen of the planet.
    const e = k.from ? clamp((k.s - 0.3) / 1.6) : 1, way = (a, b) => {
      const v = b.map((q, i) => (k.from ? a[i] + (q - a[i]) * e : q)), n = Math.hypot(...v);
      return seen(v.map((q) => q / n), P, lc);
    };
    if (e >= 1) k.from = undefined;
    gl.uniform3fv(F.u("c"), way(k.from?.dir, k.dir));
    gl.uniform3fv(F.u("up"), way(k.from?.up, k.up));
    gl.uniform4f(F.u("dome"), d.s, d.h, d.o, d.b);
    gl.uniform2f(F.u("nose"), k.j, k.j2);
    gl.activeTexture(gl.TEXTURE0);
    gl.bindTexture(gl.TEXTURE_2D, k.tex);
    gl.uniform1i(F.u("pic"), 0);
    gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
  };

  // --- the hand ---
  // How far along the planet's own turning a point is, in degrees from its middle; and along its axis.
  const along = (p, x, y) => {
    const P = GLOBE.spec(cur), cr = Math.cos(P.roll), sr = Math.sin(P.roll), dx = (x - p.cx) / p.r, dy = (y - p.cy) / p.r, a = dx * cr - dy * sr, b = dx * sr + dy * cr, e = Math.max(-0.94, Math.min(0.94, a));
    return [Math.asin(e) / RAD + ((a - e) / 0.34) / RAD, b];
  };
  const loop = (p, x, y, dx, dy) => {
    const { rx: x0, ry: y0, tilt, spin = 1, rows } = ringsOf(cur, p)[held.ring] ?? ringsOf(cur, p).at(-1), k = rows ? 1.55 : 1, rx = x0 * k, ry = y0 * k, ct = Math.cos(tilt), st = Math.sin(tilt), X = (x - p.cx) * ct + (y - p.cy) * st, Y = -(x - p.cx) * st + (y - p.cy) * ct, U = dx * ct + dy * st, V = -dx * st + dy * ct, a = Math.atan2(Y / ry, X / rx);
    const tx = -Math.sin(a) * rx, ty = Math.cos(a) * ry, l = Math.hypot(tx, ty), L = Math.PI * (3 * (rx + ry) - Math.sqrt((3 * rx + ry) * (rx + 3 * ry)));
    // A shell's go round it evenly, so at its ends, going away from us, more for the same way of the hand.
    return rows ? (U * tx + V * ty) / l / L : (U * tx + V * ty) / Math.max(l, rx * 0.45) ** 2 / TAU / spin;
  };
  const speedOf = (h) => {
    const t = h.t, near = h.trail.filter((k) => t - k.t < 90);
    if (near.length < 2) return 0;
    const span = Math.max(12, t - near[0].t);
    return (near.reduce((n, k) => n + k.d, 0) - near[0].d) / (span / 1000);
  };
  let wallNow = 0, last = 0;
  const hand = {
    grab: ({ what, ring, x, y, t }) => {
      const s = what === "belt" ? belt : ball;
      held = { what, ring, x, y, t, t0: t, from: last, was: s.v, trail: [], moved: 0, sent: false, face: what === "ball" ? stuck.find((k) => k.on === cur)?.key : undefined };
      s.v = 0;
    },
    drag: ({ x, y, t }) => {
      if (!held) return;
      const p = places[cur];
      let d;
      if (held.what === "belt") belt.a += d = loop(p, held.x, held.y, x - held.x, y - held.y);
      else {
        const [a0, b0] = along(p, held.x, held.y), [a1, b1] = along(p, x, y);
        d = a1 - a0;
        ball.a += d;
        // The further it leans, the harder it pulls.
        nod.a += (b1 - b0) * 0.75 * Math.max(0.12, 1 - Math.abs(nod.a) / 0.6);
        nod.v = 0;
      }
      held.moved += Math.hypot(x - held.x, y - held.y);
      ((held.x = x), (held.y = y), (held.t = t));
      held.trail.push({ t, d });
      if (held.trail.length > 24) held.trail.shift();
    },
    drop: ({ t }) => {
      if (!held) return;
      const s = held.what === "belt" ? belt : ball, most = held.what === "belt" ? 1.8 : 1500;
      if (t - held.t > 70) held.trail = [];
      held.t = t;
      let v = speedOf(held);
      // Whipped again the way it goes, as a top: the new blow on what it had.
      if (v * held.was > 0 && t - held.t0 < 420) v += held.was * 0.8;
      else if (!v && held.moved < 6 && t - held.t0 < 220) v = held.was * 0.5; // a tap slows it
      s.v = Math.max(-most, Math.min(most, v));
      held = null;
    },
    /** A picture put on the planet shown at (x, y), as large as `size` in the hand: it spreads over
     *  the whole of it, which goes round with it. The one worn before comes off. */
    stick: ({ key, pic, x, y, size }) => {
      const p = places[cur], P = GLOBE.spec(cur), lc = turned(cur, wallNow);
      let X = (x - p.cx) / p.r, Y = -(y - p.cy) / p.r;
      const l = Math.hypot(X, Y);
      if (l > 0.9) ((X *= 0.9 / l), (Y *= 0.9 / l));
      const face = (X, Y) => {
        const c = [X, Y, Math.sqrt(1 - X * X - Y * Y)], u = [-c[0] * Y, 1 - Y * Y, -c[2] * Y], n = Math.hypot(...u);
        return { dir: own(c, P, lc), up: own(u.map((q) => q / n), P, lc) };
      };
      const was = stuck.find((k) => k.on === cur);
      if (was) (hand.peel(was), say({ off: was.key }));
      stuck.push({ key, on: cur, ...face(X * 0.25, 0), from: face(X, Y), tex: tex(0, 0, pic, true), s: Math.asin(Math.min(0.9, size / 2 / p.r)), sv: 0, h: 0.01, hv: 0, j: 0, jv: 0, j2: 0, j2v: 0, at: last });
      const k = stuck.at(-1);
      say({ stuck: { key, on: cur, dir: k.dir, up: k.up } });
    },
    /** Those stuck before, as the page was here last. */
    restore: (all) => {
      for (const { key, on, dir, up, pic } of all) stuck.push({ key, on, dir, up, tex: tex(0, 0, pic, true), s: WHOLE, sv: 0, h: NOSE, hv: 0, j: 0, jv: 0, j2: 0, j2v: 0 });
    },
    peel: ({ key }) => {
      const i = stuck.findIndex((k) => k.key === key);
      if (i < 0) return;
      gl.deleteTexture(stuck[i].tex);
      stuck.splice(i, 1);
    },
  };

  /** Moves all by dt seconds. */
  const live = (dt, now) => {
    // Its place changed with the page the same size (the line under it): it goes over to it.
    if (goal) {
      const p = places[cur], q = goal[cur], k = 1 - Math.exp(-dt / 0.16);
      let left = 0;
      const go = (p, q) => {
        for (const i in q) if (typeof q[i] === "number") ((left = Math.max(left, Math.abs(q[i] - p[i]))), (p[i] += (q[i] - p[i]) * k));
      };
      go(p, q);
      q.rings.forEach((g, i) => go(p.rings[i], g));
      if (left < 0.05) ((places = goal), (goal = null));
    }
    if (still) ((wheel.at = wheel.to), (wheel.v = 0));
    if (wheel.at !== wheel.to) {
      ((wheel.v += (30 * (wheel.to - wheel.at) - 10.5 * wheel.v) * dt), (wheel.at += wheel.v * dt));
      if (Math.abs(wheel.to - wheel.at) + Math.abs(wheel.v) < 0.001) ((wheel.at = wheel.to), (wheel.v = 0));
    }
    if (held && held.face && !held.sent && now - held.from > 900 && held.moved < 12) {
      held.sent = true;
      say({ lift: held.face, x: held.x, y: held.y });
    }
    const v0 = ball.v + (held?.what === "ball" ? speedOf(held) : 0);
    for (const [s, f, k] of [[ball, 0.42, 14], [belt, 0.42, 0.012]]) {
      if (held && (held.what === "belt" ? belt : ball) === s) continue;
      s.a += s.v * dt;
      // The drag of the air, and a little of the ground that stops it at last.
      s.v *= Math.exp(-f * dt);
      s.v = Math.abs(s.v) < k * dt ? 0 : s.v - Math.sign(s.v) * k * dt;
    }
    ball.a %= 360;
    belt.a %= 1;
    if (!(held?.what === "ball")) ((nod.v += (-70 * nod.a - 6.5 * nod.v) * dt), (nod.a += nod.v * dt));
    // A face is soft: it spreads past its size and back, its nose lags behind a turn and wobbles after;
    // once on, the planet is off with it.
    const pull = Math.max(-1, Math.min(1, (v0 - (live.v ?? v0)) / 260));
    live.v = v0;
    for (const k of stuck) {
      ((k.sv += (60 * (WHOLE - k.s) - 9 * k.sv) * dt), (k.s += k.sv * dt));
      ((k.hv += (120 * (NOSE - k.h) - 6 * k.hv) * dt), (k.h = Math.max(0.004, Math.min(0.5, k.h + k.hv * dt))));
      if (k.at && now - k.at > 700) ((k.at = 0), k.on === cur && !held && Math.abs(ball.v) < 200 && (ball.v += ball.v < 0 ? -260 : 260));
      ((k.jv += (-170 * k.j - 7 * k.jv) * dt - pull * 2.6), (k.j = Math.max(-0.4, Math.min(0.4, k.j + k.jv * dt))));
      ((k.j2v += (-170 * k.j2 - 7 * k.j2v - nod.v * 14) * dt), (k.j2 = Math.max(-0.4, Math.min(0.4, k.j2 + k.j2v * dt))));
    }
  };
  const soft = () => stuck.some((k) => Math.abs(k.sv) + Math.abs(k.hv) + Math.abs(k.jv) + Math.abs(k.j2v) > 0.02);
  /** Whether it moves as a hand would see: then every frame, else 30 a second. */
  const lively = () => !!held || !!goal || wheel.at !== wheel.to || Math.abs(ball.v) > 6 || Math.abs(belt.v) > 0.01 || Math.abs(nod.a) + Math.abs(nod.v) > 0.004 || soft();

  const show = (n, p, dx, dy, wall, dt) => {
    const cx = p.cx + dx, cy = p.cy + dy;
    tilesOf(n, p, cx, cy, wall, move.sweep, held?.what === "belt" ? 0 : belt.v);
    tiles(back);
    sphere(n, p, cx, cy, wall, held?.what === "ball" ? 0 : ball.v * dt);
    faces(n, p, cx, cy, wall);
    tiles(front);
  };
  return {
    make,
    /** One frame: `now` in ms, `wall` in seconds (the clock on the wall, so the next page goes on where this one was). */
    frame(now, wall) {
      if (!cur || !places[cur]) return;
      const dt = Math.min(0.05, Math.max(0, (now - last) / 1000));
      last = now;
      wallNow = still ? 0 : wall;
      for (let i = 0, n = Math.max(1, Math.ceil(dt / 0.009)); i < n; i++) live(dt / n, now);
      gl.clearColor(0, 0, 0, 0);
      gl.clear(gl.COLOR_BUFFER_BIT);
      for (const [seat, n] of wheel.seats) {
        const turn = (wheel.at - seat) * (Math.PI / 2);
        if (seat !== wheel.to && Math.abs(turn) > 1.56) seat < wheel.at && wheel.seats.delete(seat);
        else if (places[n]) show(n, places[n], -move.rx * Math.sin(turn), move.ry * (1 - Math.cos(turn)), wallNow, dt);
      }
    },
    lively,
    get on() { return on; },
    tell(m) {
      // Another page has it: at once as it is told, nothing gone over to.
      if (m.anew) {
        ((goal = null), (places = {}), (held = null), wheel.seats.clear(), wheel.seats.set((wheel.at = wheel.to), m.name), (wheel.v = 0), (nod.a = nod.v = 0));
        for (const k of [...stuck]) hand.peel(k);
      }
      if (m.places) m = { ...m, places: structuredClone(m.places) };
      if (m.places) m.size?.every((x, i) => x === [W, H, dpr][i]) && places[cur] && !still ? (goal = m.places) : ((places = m.places), (goal = null));
      if (m.size && m.size.some((x, i) => x !== [W, H, dpr][i])) {
        [W, H, dpr] = m.size;
        canvas.width = Math.round(W * dpr);
        canvas.height = Math.round(H * dpr);
        gl.viewport(0, 0, canvas.width, canvas.height);
      }
      // It comes from another page's place: from there to here.
      if (m.from && !m.still) ((goal = m.places), (places = { ...m.places, [m.name]: structuredClone(m.from) }));
      if (m.move) move = m.move;
      if (m.dark !== undefined) dark = m.dark;
      if (m.still !== undefined) still = m.still;
      if (m.on !== undefined) on = m.on;
      if (m.name && m.name !== cur) (goal && ((places = goal), (goal = null)), (cur = m.name), m.anew || wheel.seats.set(++wheel.to, cur), (held = null), (begun[cur] = (m.since ?? 0) + ball.a / GLOBE.spec(cur).spin));
      for (const k of ["grab", "drag", "drop", "stick", "restore", "peel"]) if (m[k]) hand[k](m[k]);
    },
  };
}

/** Draws on `canvas` till told off; returns where to tell it. */
export function run(canvas, say) {
  const p = planet(canvas, say);
  if (!p) return null;
  canvas.addEventListener("webglcontextlost", () => say({ lost: true }));
  let raf = 0, at = -1e9;
  const step = (now) => {
    raf = p.on ? requestAnimationFrame(step) : 0;
    if (!p.lively() && now - at < 30) return;
    at = now;
    p.frame(now, Date.now() / 1000);
  };
  return (m) => {
    p.tell(m);
    if (m.again || (m.name && m.size)) (p.frame(performance.now(), Date.now() / 1000), m.turn && say({ drawn: m.turn }));
    if (p.on && !raf) raf = requestAnimationFrame(step);
    if (!p.on && raf) ((raf = cancelAnimationFrame(raf) ?? 0));
  };
}

// In a worker of its own: the first message brings the canvas.
if (typeof WorkerGlobalScope !== "undefined" && self instanceof WorkerGlobalScope) {
  let tell;
  self.onmessage = ({ data: m }) => {
    if (m.canvas) {
      tell = run(m.canvas, (x) => self.postMessage(x));
      return self.postMessage(tell ? { up: true } : { none: true });
    }
    tell?.(m);
  };
}
