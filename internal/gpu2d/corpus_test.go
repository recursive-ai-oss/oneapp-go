package gpu2d_test

import "recursiveai.org/go/onegpu"

type onegpuDevice struct{ d *onegpu.Device }

var corpus = []parityCase{
	{name: "rects", w: 320, h: 200, noPatch: true, html: `<div class=a></div><div class=b></div><div class=c></div>`,
		css: `body{margin:0;background:#fafafa}.a{position:absolute;left:10px;top:10px;width:100px;height:60px;background:#e11d48}
.b{position:absolute;left:60px;top:40px;width:120px;height:80px;background:rgba(37,99,235,.6)}
.c{position:absolute;left:200px;top:20px;width:90px;height:150px;background:#16a34a}`},
	{name: "rounded", w: 320, h: 220, noPatch: true, html: `<div class=a></div><div class=b></div><div class=c></div><div class=d></div>`,
		css: `body{margin:0}.a{position:absolute;left:10px;top:10px;width:100px;height:60px;background:#111;border-radius:12px}
.b{position:absolute;left:130px;top:10px;width:80px;height:80px;background:#e11d48;border-radius:50%}
.c{position:absolute;left:10px;top:90px;width:140px;height:100px;background:#2563eb;border-radius:40px 10px 60px 0}
.d{position:absolute;left:170px;top:110px;width:130px;height:80px;background:#f59e0b;border-radius:65px/40px}`},
	{name: "gradients", w: 360, h: 260, noPatch: true, html: `<div class=a></div><div class=b></div><div class=c></div><div class=d></div><div class=e></div><div class=f></div>`,
		css: `body{margin:0}div{position:absolute;width:100px;height:70px}
.a{left:10px;top:10px;background:linear-gradient(90deg,#f43f5e,#3b82f6)}
.b{left:120px;top:10px;background:linear-gradient(135deg,#111 0%,#111 40%,#fff 40%,#fff 60%,#ef4444 60%)}
.c{left:230px;top:10px;background:repeating-linear-gradient(45deg,#16a34a 0 8px,#fef08a 8px 16px);border-radius:14px}
.d{left:10px;top:100px;background:radial-gradient(circle at 30% 40%,#fde047,#f97316 50%,#7c2d12)}
.e{left:120px;top:100px;background:conic-gradient(from 20deg,#f00,#ff0,#0f0,#0ff,#00f,#f0f,#f00)}
.f{left:230px;top:100px;background:linear-gradient(to bottom,rgba(0,0,0,0),rgba(0,0,0,.8)),#38bdf8;border-radius:30px}`},
	{name: "borders", w: 360, h: 260, noPatch: true, html: `<div class=a></div><div class=b></div><div class=c></div><div class=d></div><div class=e></div><div class=f></div>`,
		css: `body{margin:0}div{position:absolute;width:90px;height:60px;box-sizing:border-box}
.a{left:10px;top:10px;border:1px solid #e5e5e5;border-radius:8px}
.b{left:120px;top:10px;border:6px solid #1d4ed8;border-radius:20px}
.c{left:230px;top:10px;border:3px solid #111;border-width:2px 8px 4px 1px}
.d{left:10px;top:100px;border:4px solid;border-color:#ef4444 #22c55e #3b82f6 #eab308;border-radius:12px}
.e{left:120px;top:100px;border:3px dashed #7c3aed;border-radius:10px}
.f{left:230px;top:100px;border:6px double #0f766e}`},
	{name: "shadows", w: 360, h: 260, html: `<div class=a></div><div class=b></div><div class=c></div><div class=d></div>`,
		css: `body{margin:0;background:#f4f4f5}div{position:absolute;width:100px;height:70px;background:#fff;border-radius:10px}
.a{left:30px;top:30px;box-shadow:0 1px 3px rgba(0,0,0,.2),0 1px 2px rgba(0,0,0,.12)}
.b{left:190px;top:30px;box-shadow:0 10px 25px -5px rgba(0,0,0,.3)}
.c{left:30px;top:140px;box-shadow:inset 0 2px 8px rgba(0,0,0,.35)}
.d{left:190px;top:140px;box-shadow:6px 6px 0 #6366f1}`},
	{name: "text", w: 420, h: 260, html: `<h1>Quick brown fox</h1><p>The quick brown fox jumps over the lazy dog. 0123456789</p><p class=b>Bold <i>italic</i> <u>under</u> <s>strike</s></p><p class=c>Shadowed text</p><p class=d dir=rtl>مرحبا text</p>`,
		css: `body{margin:8px;font-family:sans-serif;color:#171717}h1{font-size:30px;margin:4px 0}p{font-size:14px;margin:6px 0}.b{font-size:18px;font-weight:700}.c{font-size:22px;color:#2563eb;text-shadow:2px 2px 4px rgba(0,0,0,.4)}.d{font-size:20px}`},
	{name: "text-dpr2", w: 300, h: 140, dpr: 2, html: `<p>Scaled text 123</p><p class=s>Small print</p>`,
		css: `body{margin:10px;font-family:sans-serif}p{font-size:20px;margin:4px 0}.s{font-size:11px;color:#525252}`},
	{name: "images", w: 360, h: 260, mean: 0.6, html: `<img class=a src=pic><img class=b src=pic><img class=c src=big><img class=d src=pic><div class=e></div>`,
		css: `body{margin:0}img{position:absolute}.a{left:10px;top:10px;width:48px;height:32px}.b{left:70px;top:10px;width:144px;height:96px}
.c{left:230px;top:10px;width:100px;height:75px}.d{left:10px;top:120px;width:96px;height:64px;image-rendering:pixelated}
.e{left:120px;top:120px;width:200px;height:100px;background:url(""),#eee;background-image:url(pic);background-size:24px 16px;background-repeat:repeat}`},
	{name: "svg", w: 300, h: 160, html: `<svg width=120 height=120 viewBox="0 0 24 24" fill=none stroke="#111" stroke-width=2 stroke-linecap=round><circle cx=12 cy=12 r=9 /><path d="M8 12l3 3 5-6"/></svg><svg width=100 height=100 style="margin-left:20px"><rect x=10 y=10 width=80 height=60 rx=8 fill="#f43f5e"/><polygon points="50,5 95,95 5,95" fill="rgba(37,99,235,.5)"/></svg>`,
		css: `body{margin:10px}`},
	{name: "clips", w: 320, h: 220, html: `<div class=a><div class=in></div></div><div class=b><div class=in></div></div><div class=c></div>`,
		css: `body{margin:0}.a{position:absolute;left:10px;top:10px;width:100px;height:80px;overflow:hidden;background:#ddd}.in{width:200px;height:50px;margin:30px 0 0 -30px;background:#2563eb}
.b{position:absolute;left:130px;top:10px;width:100px;height:100px;overflow:hidden;border-radius:50%;background:#ddd}
.c{position:absolute;left:20px;top:120px;width:120px;height:80px;background:#f59e0b;clip-path:polygon(50% 0,100% 100%,0 100%)}`},
	{name: "opacity-blend", w: 320, h: 200, html: `<div class=a></div><div class=b></div><div class=c></div><div class=d></div>`,
		css: `body{margin:0;background:#fff}div{position:absolute;width:90px;height:90px}.a{left:10px;top:10px;background:#e11d48}.b{left:60px;top:40px;background:#2563eb;opacity:.5}
.c{left:180px;top:10px;background:#16a34a}.d{left:230px;top:40px;background:#f59e0b;mix-blend-mode:multiply}`},
	{name: "transforms", w: 320, h: 220, html: `<div class=a>Rot</div><div class=b>Scale text</div><div class=c></div>`,
		css: `body{margin:0;font-family:sans-serif}div{position:absolute;width:90px;height:60px;background:#6366f1;color:#fff;font-size:16px}
.a{left:30px;top:30px;transform:rotate(15deg)}.b{left:160px;top:30px;transform:scale(1.4);transform-origin:0 0;background:#0ea5e9}.c{left:30px;top:130px;transform:translate(20px,10px);border-radius:12px;background:#14b8a6}`},
	{name: "filters", w: 340, h: 200, html: `<div class=a></div><div class=b></div><div class=bg><div class=g></div></div>`,
		css: `body{margin:0}div{position:absolute;width:90px;height:70px}.a{left:20px;top:20px;background:#e11d48;filter:blur(4px)}.b{left:140px;top:20px;background:linear-gradient(90deg,#f43f5e,#3b82f6);filter:grayscale(1)}
.bg{left:20px;top:110px;width:200px;height:70px;background:linear-gradient(90deg,#16a34a,#eab308)}.g{left:60px;top:10px;width:80px;height:50px;background:rgba(255,255,255,.3);backdrop-filter:blur(5px)}`},
	{name: "mask-3d", w: 320, h: 200, html: `<div class=a></div><div class=b></div>`,
		css: `body{margin:0}div{position:absolute;width:100px;height:80px;background:#7c3aed}.a{left:20px;top:20px;-webkit-mask-image:linear-gradient(90deg,#000,transparent);mask-image:linear-gradient(90deg,#000,transparent)}
.b{left:170px;top:30px;transform:perspective(300px) rotateY(35deg)}`},
	{name: "card", w: 420, h: 300, dpr: 1, html: `<div class=card><h3>Create project</h3><p>Deploy your new project in one-click.</p><input placeholder="Name of your project"><div class=row><button class=o>Cancel</button><button>Deploy</button></div></div>`,
		css: `body{margin:0;background:#fafafa;font-family:sans-serif}.card{margin:24px;width:350px;padding:24px;background:#fff;border:1px solid #e5e5e5;border-radius:12px;box-shadow:0 1px 3px rgba(0,0,0,.1),0 1px 2px -1px rgba(0,0,0,.1);color:#0a0a0a}
h3{margin:0;font-size:24px}p{margin:6px 0 18px;color:#737373;font-size:14px}input{box-sizing:border-box;width:100%;height:36px;border:1px solid #e5e5e5;border-radius:8px;padding:0 12px;font-size:14px}
.row{display:flex;justify-content:space-between;margin-top:20px}button{height:36px;padding:0 16px;border-radius:8px;border:0;background:#171717;color:#fafafa;font-size:14px}button.o{background:#fff;color:#171717;border:1px solid #e5e5e5}`},
	{name: "card-dpr2", w: 420, h: 300, dpr: 2, html: `<div class=card><h3>Create project</h3><p>Deploy now.</p><div class=row><button>Deploy</button></div></div>`,
		css: `body{margin:0;background:#fafafa;font-family:sans-serif}.card{margin:24px;width:350px;padding:24px;background:#fff;border:1px solid #e5e5e5;border-radius:12px;box-shadow:0 4px 12px rgba(0,0,0,.15)}h3{margin:0}.row{margin-top:20px}button{height:36px;padding:0 16px;border-radius:8px;border:0;background:#171717;color:#fafafa}`},
	{name: "nested-clips", w: 320, h: 220, html: `<div class=a><div class=b><img src=pic class=p></div></div><div class=c><div class=d></div></div>`,
		css: `body{margin:0}.a{position:absolute;left:10px;top:10px;width:140px;height:120px;border-radius:24px;overflow:hidden;background:#e5e7eb}.b{margin:10px;width:100px;height:140px;overflow:hidden;border-radius:12px}.p{width:120px;height:80px;display:block}
.c{position:absolute;left:170px;top:20px;width:120px;height:120px;overflow:hidden;border-radius:50%;background:#fde68a}.d{width:200px;height:30px;margin-top:40px;background:#b45309}`},
	{name: "avatar", w: 200, h: 120, dpr: 2, html: `<img class=a src=big><span class=b>CN</span>`,
		css: `body{margin:0}.a{position:absolute;left:10px;top:10px;width:40px;height:40px;border-radius:50%}.b{position:absolute;left:70px;top:10px;width:40px;height:40px;border-radius:50%;background:#e5e5e5;font:14px sans-serif;line-height:40px;text-align:center}`},
	{name: "controls", w: 360, h: 220, html: `<input type=checkbox checked><input type=radio checked><input type=range value=40><br><input type=text value="Hello"><br><select><option>One</option></select><progress value=40 max=100></progress><button>Go</button>`,
		css: `body{margin:10px;font-family:sans-serif}input,select,progress,button{margin:6px}`},
	{name: "opacity-text", w: 320, h: 140, html: `<div class=a>Disabled label</div><div class=b>Faded<span>child</span></div>`,
		css: `body{margin:0;font-family:sans-serif;font-size:18px}.a{position:absolute;left:10px;top:10px;opacity:.5;padding:8px 14px;background:#171717;color:#fff;border-radius:8px}.b{position:absolute;left:10px;top:70px;opacity:.7;background:#2563eb;color:#fff;padding:10px}span{background:#f59e0b;margin-left:8px}`},
	{name: "fractional", w: 300, h: 160, dpr: 1.5, html: `<div class=a></div><div class=b></div><div class=c>x</div>`,
		css: `body{margin:0;font-family:sans-serif}.a{position:absolute;left:10.3px;top:10.6px;width:100.4px;height:50.5px;background:#dc2626;border-radius:9.5px}.b{position:absolute;left:20.25px;top:80.75px;width:90px;height:40px;border:1px solid #111;border-radius:5px;background:linear-gradient(#fff,#ddd)}.c{position:absolute;left:150.5px;top:20.5px;font-size:21px;width:50px;height:50px;box-shadow:0 2px 6px rgba(0,0,0,.3)}`},
	{name: "scroll", w: 300, h: 200, html: `<div class=a><div class=t>one</div><div class=t>two</div><div class=t>three</div><div class=t>four</div><div class=t>five</div></div>`,
		css: `body{margin:0;font-family:sans-serif}.a{position:absolute;left:10px;top:10px;width:200px;height:120px;overflow:auto;border:1px solid #ccc}.t{height:50px;border-bottom:1px solid #eee;line-height:50px;padding-left:10px}`},
	{name: "outline-misc", w: 300, h: 160, html: `<div class=a>focus</div><div class=b></div><div class=c>Link <a href="#">underline</a></div>`,
		css: `body{margin:0;font-family:sans-serif}.a{position:absolute;left:20px;top:20px;width:80px;height:40px;outline:2px solid #2563eb;outline-offset:2px;background:#fff}.b{position:absolute;left:140px;top:20px;width:90px;height:60px;background:#0ea5e9;border-radius:30px 6px;box-shadow:0 0 0 3px rgba(14,165,233,.35)}.c{position:absolute;left:20px;top:100px;font-size:16px}`},
}
