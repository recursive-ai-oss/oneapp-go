// One shader draws every native item of a display list as an instanced
// quad. Each instance names a rectangle in the item's own space, the
// matrix that maps that space to device pixels, and what to paint in it.
// Colours leave the pixel stage premultiplied and are blended on the
// encoded sRGB values, as the CPU rasterizer does.

struct Push {
    float2 target;  // target size in pixels
    float2 lutSize;
    float2 origin;  // device pixel of the target's top-left corner
    float2 pad;
};
[[vk::push_constant]] Push pc;

[[vk::binding(0, 0)]] Texture2D<float4> Tex;
[[vk::binding(1, 0)]] SamplerState Smp;
[[vk::binding(2, 0)]] Texture2D<float4> Lut;
[[vk::binding(3, 0)]] SamplerState LutSmp;

// Kinds of instance.
static const int KFill = 0;     // rounded-rectangle fill, solid or gradient
static const int KRing = 1;     // area between two rounded rectangles
static const int KImage = 2;    // texture drawn in a rounded rectangle
static const int KTiled = 3;    // texture repeated over a rectangle
static const int KReplace = 4;  // opaque texels copied as they are
static const int KClear = 5;    // solid colour copied as it is

struct VSIn {
    [[vk::location(0)]] float4 quad : A0;   // x0 y0 x1 y1, local space
    [[vk::location(1)]] float4 rect : A1;   // x y w h of the shape
    [[vk::location(2)]] float4 m0 : A2;     // a b c d
    [[vk::location(3)]] float4 m1 : A3;     // e f aa kind
    [[vk::location(4)]] float4 rx : A4;     // horizontal radii tl tr br bl
    [[vk::location(5)]] float4 ry : A5;     // vertical radii tl tr br bl
    [[vk::location(6)]] float4 color : A6;  // premultiplied
    [[vk::location(7)]] float4 p0 : A7;     // gradient geometry / inner rect
    [[vk::location(8)]] float4 p1 : A8;     // gradient: kind row lo hi
    [[vk::location(9)]] float4 p2 : A9;     // texture rectangle u0 v0 u1 v1 / angle
    [[vk::location(10)]] float4 p3 : A10;   // tile cell size and tile size / inner radii
    [[vk::location(11)]] float4 cr : A11;   // rounded clip in device pixels: x y w h (w = 0: none)
    [[vk::location(12)]] float4 crx : A12;  // its horizontal radii tl tr br bl
    [[vk::location(13)]] float4 cry : A13;  // its vertical radii
    uint vid : SV_VertexID;
};

struct VSOut {
    float4 pos : SV_Position;
    [[vk::location(0)]] float2 local : TEXCOORD0;
    [[vk::location(1)]] nointerpolation float4 rect : TEXCOORD1;
    [[vk::location(2)]] nointerpolation float4 info : TEXCOORD2;   // aa kind
    [[vk::location(3)]] nointerpolation float4 rx : TEXCOORD3;
    [[vk::location(4)]] nointerpolation float4 ry : TEXCOORD4;
    [[vk::location(5)]] nointerpolation float4 color : TEXCOORD5;
    [[vk::location(6)]] nointerpolation float4 p0 : TEXCOORD6;
    [[vk::location(7)]] nointerpolation float4 p1 : TEXCOORD7;
    [[vk::location(8)]] nointerpolation float4 p2 : TEXCOORD8;
    [[vk::location(9)]] nointerpolation float4 p3 : TEXCOORD9;
    [[vk::location(10)]] nointerpolation float4 cr : TEXCOORD10;
    [[vk::location(11)]] nointerpolation float4 crx : TEXCOORD11;
    [[vk::location(12)]] nointerpolation float4 cry : TEXCOORD12;
};

VSOut vs(VSIn i) {
    // Triangle strip: 0 1 2 3 = (x0,y0) (x1,y0) (x0,y1) (x1,y1).
    float2 c = float2((i.vid & 1u) != 0u ? i.quad.z : i.quad.x, (i.vid & 2u) != 0u ? i.quad.w : i.quad.y);
    float2 d = float2(i.m0.x * c.x + i.m0.z * c.y + i.m1.x, i.m0.y * c.x + i.m0.w * c.y + i.m1.y) - pc.origin;
    VSOut o;
    o.pos = float4(d.x / pc.target.x * 2.0 - 1.0, 1.0 - d.y / pc.target.y * 2.0, 0.0, 1.0);
    o.local = c;
    o.rect = i.rect;
    o.info = float4(i.m1.z, i.m1.w, 0, 0);
    o.rx = i.rx;
    o.ry = i.ry;
    o.color = i.color;
    o.p0 = i.p0;
    o.p1 = i.p1;
    o.p2 = i.p2;
    o.p3 = i.p3;
    o.cr = i.cr;
    o.crx = i.crx;
    o.cry = i.cry;
    return o;
}

// Signed distance (local units, negative inside) to a rectangle whose
// corners are quarter ellipses. The rectangle's own distance is raised by each
// corner's arc where the point lies beyond that corner's centre lines, so
// corners of different sizes need no quadrant test.
float rrDist(float2 p, float4 r, float4 rx, float4 ry) {
    float2 hf = r.zw * 0.5;
    float2 q = p - (r.xy + hf);
    float2 a = abs(q) - hf;
    float d = max(a.x, a.y);
    // Corners tl tr br bl: outward direction and centre.
    float2 o0 = float2(-1.0, -1.0); float2 o1 = float2(1.0, -1.0);
    float2 o2 = float2(1.0, 1.0);   float2 o3 = float2(-1.0, 1.0);
    float2 c0 = r.xy + float2(rx.x, ry.x);
    float2 c1 = float2(r.x + r.z - rx.y, r.y + ry.y);
    float2 c2 = float2(r.x + r.z - rx.z, r.y + r.w - ry.z);
    float2 c3 = float2(r.x + rx.w, r.y + r.w - ry.w);
    for (int k = 0; k < 4; k++) {
        float2 o = k == 0 ? o0 : (k == 1 ? o1 : (k == 2 ? o2 : o3));
        float2 c = k == 0 ? c0 : (k == 1 ? c1 : (k == 2 ? c2 : c3));
        float2 rad = float2(rx[k], ry[k]);
        float2 v = (p - c) * o;
        if (rad.x > 0.0 && rad.y > 0.0 && v.x > 0.0 && v.y > 0.0) {
            float2 e = v / rad;
            float l = length(e);
            float g = length(v / (rad * rad)) / max(l, 1e-6);
            d = max(d, (l - 1.0) / max(g, 1e-6));
        }
    }
    return d;
}

float cover(float dist, float aa) {
    return saturate(0.5 - dist / aa);
}

float4 gradient(VSOut i) {
    float kind = i.p1.x;
    float t;
    float2 p = i.local;
    if (kind < 1.5) {
        float2 a = i.p0.xy;
        float2 ab = i.p0.zw - a;
        float dd = dot(ab, ab);
        t = dd > 0.0 ? dot(p - a, ab) / dd : 1.0;
    } else if (kind < 2.5) {
        float2 e = (p - i.p0.xy) / max(i.p0.zw, float2(1e-6, 1e-6));
        t = length(e);
    } else {
        float2 dv = p - i.p0.xy;
        float a = atan2(dv.x, -dv.y) - i.p2.x;
        t = frac(a / 6.283185307179586);
    }
    float lo = i.p1.z;
    float hi = i.p1.w;
    float u = (t - lo) / max(hi - lo, 1e-9);
    if (i.p2.y > 0.5) { u = frac(u); } else { u = saturate(u); }
    u = (u * (pc.lutSize.x - 1.0) + 0.5) / pc.lutSize.x;
    float v = (i.p1.y + 0.5) / pc.lutSize.y;
    return Lut.SampleLevel(LutSmp, float2(u, v), 0);
}

float4 shade(VSOut i) {
    int kind = (int)(i.info.y + 0.5);
    float aa = max(i.info.x, 1e-6);
    if (kind == 4) {
        // Replace: texels land one for one on the device pixels.
        float2 uv = lerp(i.p2.xy, i.p2.zw, (i.local - i.rect.xy) / i.rect.zw);
        return Tex.SampleLevel(Smp, uv, 0);
    }
    if (kind == 5) {
        return i.color;
    }
    float cov = cover(rrDist(i.local, i.rect, i.rx, i.ry), aa);
    if (kind == 1) {
        float inner = cover(rrDist(i.local, i.p0, i.p3, i.p2), aa);
        cov = cov * (1.0 - inner);
        return i.color * cov;
    }
    if (kind == 2) {
        float2 uv = lerp(i.p2.xy, i.p2.zw, (i.local - i.rect.xy) / i.rect.zw);
        uv = clamp(uv, i.p1.xy, i.p1.zw);
        return Tex.SampleLevel(Smp, uv, 0) * (cov * i.color.a);
    }
    if (kind == 3) {
        // p0: x y of the tile area origin, w h of the tile area; p3: cell w h, tile w h.
        float2 rel = i.local - i.rect.xy;
        float2 cell = i.p3.xy;
        float2 cu = rel - floor(rel / cell) * cell;
        float2 tile = i.p3.zw;
        float2 inside = step(cu, tile);
        float2 uv = lerp(i.p2.xy, i.p2.zw, saturate(cu / tile));
        uv = clamp(uv, i.p1.xy, i.p1.zw);
        float4 t = Tex.SampleLevel(Smp, uv, 0);
        float a = inside.x * inside.y;
        // The area is a plain rectangle clipped by the pixel scissor and the quad.
        float2 ar = step(i.p0.xy, i.local) * step(i.local, i.p0.xy + i.p0.zw);
        return t * (a * ar.x * ar.y * i.color.a);
    }
    float4 c = i.color;
    if (i.p1.x > 0.5) {
        c = gradient(i);
    }
    return c * cov;
}

float4 ps(VSOut i) : SV_Target {
    float4 c = shade(i);
    if (i.cr.z > 0.0) {
        c = c * cover(rrDist(i.pos.xy + pc.origin, i.cr, i.crx, i.cry), 1.0);
    }
    return c;
}
