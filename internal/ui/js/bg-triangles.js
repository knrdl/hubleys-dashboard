/**
 * @file Triangles background (mode "triangles"): jittered-grid Delaunay
 * triangulation colored by centroid in Lab space (cell 75, variance
 * 0.75, random colorbrewer palette); seed persisted in localStorage with
 * a 1 h TTL. Only the bitmap size is set, never canvas.style — an inline
 * size would freeze the .bg-triangles element on window resize.
 */
(function() {
    'use strict';

    const canvas = document.querySelector('canvas.bg-triangles');
    if (!canvas) {
        return;
    }
    const ctx = canvas.getContext('2d');
    if (!ctx) {
        return;
    }

    const CELL = 75;
    const VARIANCE = 0.75;
    const STORE_KEY = 'hubleys:background:triangles-seed';
    const TTL_SECONDS = 3600;

    /**
     * Seeded PRNG (mulberry32 + xmur3) so one seed yields one stable
     * pattern; no seed = random per page load.
     * @param {string} [seed] - string seed
     * @returns {function(): number} floats in [0, 1)
     */
    function makeRng(seed) {
        if (!seed) {
            seed = Math.random().toString(36);
        }
        let h = 1779033703 ^ seed.length;
        for (let i = 0; i < seed.length; i++) {
            h = Math.imul(h ^ seed.charCodeAt(i), 3432918353);
            h = (h << 13) | (h >>> 19);
        }
        const nextHash = function() {
            h = Math.imul(h ^ (h >>> 16), 2246822507);
            h = Math.imul(h ^ (h >>> 13), 3266489909);
            h = (h ^ (h >>> 16)) >>> 0;
            return h;
        };
        let a = nextHash();
        return function() {
            a = (a + 0x6D2B79F5) | 0;
            let t = Math.imul(a ^ (a >>> 15), 1 | a);
            t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
            return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
        };
    }

    /**
     * Jittered grid covering the viewport plus a margin, so the
     * triangulation has triangles past every edge.
     * @param {number} width - viewport px
     * @param {number} height - viewport px
     * @param {function(): number} rand - PRNG in [0, 1)
     * @returns {number[][]} [x, y] points
     */
    function gridPoints(width, height, rand) {
        const cols = Math.floor(width / CELL) + 4;
        const rows = Math.floor(height / CELL) + 4;
        const offX = (cols * CELL - width) / 2;
        const offY = (rows * CELL - height) / 2;
        const jitter = CELL * VARIANCE;
        const half = CELL / 2;
        const points = [];
        for (let row = 0; row < rows; row++) {
            for (let col = 0; col < cols; col++) {
                points.push([
                    col * CELL - offX + half + (rand() - 0.5) * jitter,
                    row * CELL - offY + half + (rand() - 0.5) * jitter
                ]);
            }
        }
        return points;
    }

    /**
     * Circumcircle of triangle (a,b,c).
     * @returns {number[]|null} [centerX, centerY, radiusSquared], or null
     * when the points are (near-)collinear
     */
    function circumcircle(ax, ay, bx, by, cx, cy) {
        const d = 2 * (ax * (by - cy) + bx * (cy - ay) + cx * (ay - by));
        if (Math.abs(d) < 1e-12) {
            return null;
        }
        const a2 = ax * ax + ay * ay;
        const b2 = bx * bx + by * by;
        const c2 = cx * cx + cy * cy;
        const ux = (a2 * (by - cy) + b2 * (cy - ay) + c2 * (ay - by)) / d;
        const uy = (a2 * (cx - bx) + b2 * (ax - cx) + c2 * (bx - ax)) / d;
        return [ux, uy, (ax - ux) * (ax - ux) + (ay - uy) * (ay - uy)];
    }

    /**
     * Bowyer-Watson Delaunay triangulation.
     * @param {number[][]} points - [x, y] points
     * @returns {number[][]} [i, j, k] index triples into points
     */
    function triangulate(points) {
        let minX = Infinity;
        let minY = Infinity;
        let maxX = -Infinity;
        let maxY = -Infinity;
        for (let i = 0; i < points.length; i++) {
            const p = points[i];
            if (p[0] < minX) {
                minX = p[0];
            }
            if (p[1] < minY) {
                minY = p[1];
            }
            if (p[0] > maxX) {
                maxX = p[0];
            }
            if (p[1] > maxY) {
                maxY = p[1];
            }
        }
        const span = Math.max(maxX - minX, maxY - minY) || 1;
        const midX = (minX + maxX) / 2;
        const midY = (minY + maxY) / 2;
        const n = points.length;
        const all = points.concat([
            [midX - 20 * span, midY - span],
            [midX, midY + 20 * span],
            [midX + 20 * span, midY - span]
        ]);
        let triangles = [[n, n + 1, n + 2]];
        for (let i = 0; i < n; i++) {
            const p = all[i];
            const bad = [];
            const keep = [];
            for (let t = 0; t < triangles.length; t++) {
                const tri = triangles[t];
                const c = circumcircle(
                    all[tri[0]][0], all[tri[0]][1],
                    all[tri[1]][0], all[tri[1]][1],
                    all[tri[2]][0], all[tri[2]][1]
                );
                const dx = p[0] - (c ? c[0] : Infinity);
                const dy = p[1] - (c ? c[1] : Infinity);
                if (c && dx * dx + dy * dy < c[2]) {
                    bad.push(tri);
                } else {
                    keep.push(tri);
                }
            }
            // The cavity boundary is the set of bad-triangle edges that are
            // not shared by two bad triangles.
            const boundary = [];
            for (let b = 0; b < bad.length; b++) {
                const tri = bad[b];
                for (let e = 0; e < 3; e++) {
                    const a = tri[e];
                    const c = tri[(e + 1) % 3];
                    let shared = false;
                    for (let b2 = 0; b2 < bad.length && !shared; b2++) {
                        if (b2 === b) {
                            continue;
                        }
                        const other = bad[b2];
                        for (let e2 = 0; e2 < 3; e2++) {
                            if (other[e2] === c && other[(e2 + 1) % 3] === a) {
                                shared = true;
                                break;
                            }
                        }
                    }
                    if (!shared) {
                        boundary.push([a, c]);
                    }
                }
            }
            triangles = keep;
            for (let b = 0; b < boundary.length; b++) {
                triangles.push([boundary[b][0], boundary[b][1], i]);
            }
        }
        const result = [];
        for (let t = 0; t < triangles.length; t++) {
            const tri = triangles[t];
            if (tri[0] < n && tri[1] < n && tri[2] < n) {
                result.push(tri);
            }
        }
        return result;
    }

    /**
     * Colorbrewer palettes (9 shades, light to dark); one picked at
     * random per page load.
     * @type {string[][]}
     */
    const PALETTES = [
        ['#ffffe5', '#f7fcb9', '#d9f0a3', '#addd8e', '#78c679', '#41ab5d', '#238443', '#006837', '#004529'],
        ['#ffffd9', '#edf8b1', '#c7e9b4', '#7fcdbb', '#41b6c4', '#1d91c0', '#225ea8', '#253494', '#081d58'],
        ['#f7fcf0', '#e0f3db', '#ccebc5', '#a8ddb5', '#7bccc4', '#4eb3d3', '#2b8cbe', '#0868ac', '#084081'],
        ['#f7fcfd', '#e5f5f9', '#ccece6', '#99d8c9', '#66c2a4', '#41ae76', '#238b45', '#006d2c', '#00441b'],
        ['#fff7fb', '#ece2f0', '#d0d1e6', '#a6bddb', '#67a9cf', '#3690c0', '#02818a', '#016c59', '#014636'],
        ['#fff7fb', '#ece7f2', '#d0d1e6', '#a6bddb', '#74a9cf', '#3690c0', '#0570b0', '#045a8d', '#023858'],
        ['#f7fcfd', '#e0ecf4', '#bfd3e6', '#9ebcda', '#8c96c6', '#8c6bb1', '#88419d', '#810f7c', '#4d004b'],
        ['#fff7f3', '#fde0dd', '#fcc5c0', '#fa9fb5', '#f768a1', '#dd3497', '#ae017e', '#7a0177', '#49006a'],
        ['#f7f4f9', '#e7e1ef', '#d4b9da', '#c994c7', '#df65b0', '#e7298a', '#ce1256', '#980043', '#67001f'],
        ['#fff7ec', '#fee8c8', '#fdd49e', '#fdbb84', '#fc8d59', '#ef6548', '#d7301f', '#b30000', '#7f0000'],
        ['#ffffcc', '#ffeda0', '#fed976', '#feb24c', '#fd8d3c', '#fc4e2a', '#e31a1c', '#bd0026', '#800026'],
        ['#ffffe5', '#fff7bc', '#fee391', '#fec44f', '#fe9929', '#ec7014', '#cc4c02', '#993404', '#662506'],
        ['#fcfbfd', '#efedf5', '#dadaeb', '#bcbddc', '#9e9ac8', '#807dba', '#6a51a3', '#54278f', '#3f007d'],
        ['#f7fbff', '#deebf7', '#c6dbef', '#9ecae1', '#6baed6', '#4292c6', '#2171b5', '#08519c', '#08306b'],
        ['#f7fcf5', '#e5f5e0', '#c7e9c0', '#a1d99b', '#74c476', '#41ab5d', '#238b45', '#006d2c', '#00441b'],
        ['#fff5eb', '#fee6ce', '#fdd0a2', '#fdae6b', '#fd8d3c', '#f16913', '#d94801', '#a63603', '#7f2704'],
        ['#fff5f0', '#fee0d2', '#fcbba1', '#fc9272', '#fb6a4a', '#ef3b2c', '#cb181d', '#a50f15', '#67000d'],
        ['#ffffff', '#f0f0f0', '#d9d9d9', '#bdbdbd', '#969696', '#737373', '#525252', '#252525', '#000000'],
        ['#7f3b08', '#b35806', '#e08214', '#fdb863', '#fee0b6', '#f7f7f7', '#d8daeb', '#b2abd2', '#8073ac', '#542788', '#2d004b'],
        ['#543005', '#8c510a', '#bf812d', '#dfc27d', '#f6e8c3', '#f5f5f5', '#c7eae5', '#80cdc1', '#35978f', '#01665e', '#003c30'],
        ['#40004b', '#762a83', '#9970ab', '#c2a5cf', '#e7d4e8', '#f7f7f7', '#d9f0d3', '#a6dba0', '#5aae61', '#1b7837', '#00441b'],
        ['#8e0152', '#c51b7d', '#de77ae', '#f1b6da', '#fde0ef', '#f7f7f7', '#e6f5d0', '#b8e186', '#7fbc41', '#4d9221', '#276419'],
        ['#67001f', '#b2182b', '#d6604d', '#f4a582', '#fddbc7', '#f7f7f7', '#d1e5f0', '#92c5de', '#4393c3', '#2166ac', '#053061'],
        ['#67001f', '#b2182b', '#d6604d', '#f4a582', '#fddbc7', '#ffffff', '#e0e0e0', '#bababa', '#878787', '#4d4d4d', '#1a1a1a'],
        ['#a50026', '#d73027', '#f46d43', '#fdae61', '#fee090', '#ffffbf', '#e0f3f8', '#abd9e9', '#74add1', '#4575b4', '#313695'],
        ['#9e0142', '#d53e4f', '#f46d43', '#fdae61', '#fee08b', '#ffffbf', '#e6f598', '#abdda4', '#66c2a5', '#3288bd', '#5e4fa2'],
        ['#a50026', '#d73027', '#f46d43', '#fdae61', '#fee08b', '#ffffbf', '#d9ef8b', '#a6d96a', '#66bd63', '#1a9850', '#006837']
    ];

    /**
     * @param {string} hex - "#rgb" .. "#rrggbb"
     * @returns {number[]} [r, g, b] each in 0..1
     */
    function hexToRgb(hex) {
        return [
            parseInt(hex.slice(1, 3), 16) / 255,
            parseInt(hex.slice(3, 5), 16) / 255,
            parseInt(hex.slice(5, 7), 16) / 255
        ];
    }

    /**
     * sRGB (0..1 per channel) to CIE Lab (D65).
     * @returns {number[]} [L, a, b]
     */
    function rgbToLab(r, g, b) {
        const lin = function(c) {
            return c <= 0.04045 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4);
        };
        const x = (0.4124 * lin(r) + 0.3576 * lin(g) + 0.1805 * lin(b)) / 0.95047;
        const y = 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
        const z = (0.0193 * lin(r) + 0.1192 * lin(g) + 0.9505 * lin(b)) / 1.08883;
        const f = function(t) {
            return t > 0.008856 ? Math.cbrt(t) : 7.787 * t + 16 / 116;
        };
        return [116 * f(y) - 16, 500 * (f(x) - f(y)), 200 * (f(y) - f(z))];
    }

    /**
     * @param {number[]} lab - [L, a, b]
     * @returns {string} rgb(...) CSS color
     */
    function labToCss(lab) {
        const fy = (lab[0] + 16) / 116;
        const fx = fy + lab[1] / 500;
        const fz = fy - lab[2] / 200;
        const inv = function(t) {
            const t3 = t * t * t;
            return t3 > 0.008856 ? t3 : (t - 16 / 116) / 7.787;
        };
        const x = 0.95047 * inv(fx);
        const y = inv(fy);
        const z = 1.08883 * inv(fz);
        const r = 3.2406 * x - 1.5372 * y - 0.4986 * z;
        const g = -0.9689 * x + 1.8758 * y + 0.0415 * z;
        const b = 0.0557 * x - 0.2040 * y + 1.057 * z;
        const gam = function(c) {
            const s = c <= 0.0031308 ? 12.92 * c : 1.055 * Math.pow(c, 1 / 2.4) - 0.055;
            return Math.round(Math.max(0, Math.min(1, s)) * 255);
        };
        return 'rgb(' + gam(r) + ',' + gam(g) + ',' + gam(b) + ')';
    }

    function paletteLabs(palette) {
        const labs = [];
        for (let i = 0; i < palette.length; i++) {
            const rgb = hexToRgb(palette[i]);
            labs.push(rgbToLab(rgb[0], rgb[1], rgb[2]));
        }
        return labs;
    }

    /**
     * Palette color at t in [0, 1], interpolated in Lab space.
     * @param {number[][]} labs - from paletteLabs
     * @param {number} t - position, clamped to [0, 1]
     * @returns {number[]} interpolated [L, a, b]
     */
    function scaleLab(labs, t) {
        if (labs.length === 1) {
            return labs[0];
        }
        const pos = Math.max(0, Math.min(1, t)) * (labs.length - 1);
        const i = Math.min(Math.floor(pos), labs.length - 2);
        const frac = pos - i;
        return [
            labs[i][0] + (labs[i + 1][0] - labs[i][0]) * frac,
            labs[i][1] + (labs[i + 1][1] - labs[i][1]) * frac,
            labs[i][2] + (labs[i + 1][2] - labs[i][2]) * frac
        ];
    }

    const width = window.innerWidth;
    const height = window.innerHeight;
    if (width <= 0 || height <= 0) {
        return;
    }

    /**
     * @returns {string|null} the stored seed, or null when missing,
     * expired (TTL), malformed, or localStorage throws (private mode)
     */
    function readSeed() {
        try {
            const raw = window.localStorage.getItem(STORE_KEY);
            if (!raw) {
                return null;
            }
            const entry = JSON.parse(raw);
            if (!entry || typeof entry.seed !== 'string' || !entry.seed) {
                return null;
            }
            if (typeof entry.expiresAt !== 'number') {
                return null;
            }
            if (Math.floor(Date.now() / 1000) >= entry.expiresAt) {
                return null;
            }
            return entry.seed;
        } catch (e) {
            console.error('could not read stored triangles seed:', e);
            return null;
        }
    }

    function writeSeed(seed) {
        try {
            const entry = {
                seed: seed,
                expiresAt: Math.floor(Date.now() / 1000) + TTL_SECONDS
            };
            window.localStorage.setItem(STORE_KEY, JSON.stringify(entry));
        } catch (e) {
            console.error('could not store triangles seed:', e);
        }
    }

    let seed = readSeed();
    if (!seed) {
        seed = Math.random().toString(36);
        writeSeed(seed);
    }
    const rand = makeRng(seed);
    const points = gridPoints(width, height, rand);
    const triangles = triangulate(points);
    const labs = paletteLabs(PALETTES[Math.floor(rand() * PALETTES.length)]);

    // Bitmap at device resolution; the .bg-triangles class (width/height
    // 100%) displays it at viewport size, and because no inline style is
    // ever set the element keeps stretching when the window resizes.
    const backing = ctx.webkitBackingStorePixelRatio || ctx.mozBackingStorePixelRatio || ctx.msBackingStorePixelRatio || ctx.oBackingStorePixelRatio || ctx.backingStorePixelRatio || 1;
    const dpr = (window.devicePixelRatio || 1) / backing;
    canvas.width = Math.round(width * dpr);
    canvas.height = Math.round(height * dpr);
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);

    // Per-triangle path + fill color.
    const shapes = [];
    for (let t = 0; t < triangles.length; t++) {
        const tri = triangles[t];
        const ax = points[tri[0]][0];
        const ay = points[tri[0]][1];
        const bx = points[tri[1]][0];
        const by = points[tri[1]][1];
        const cx = points[tri[2]][0];
        const cy = points[tri[2]][1];
        const mx = (ax + bx + cx) / 3;
        const my = (ay + by + cy) / 3;
        const colX = scaleLab(labs, mx / width);
        const colY = scaleLab(labs, my / height);
        shapes.push({
            path: [ax, ay, bx, by, cx, cy],
            css: labToCss([
                (colX[0] + colY[0]) / 2,
                (colX[1] + colY[1]) / 2,
                (colX[2] + colY[2]) / 2
            ])
        });
    }

    // Two passes: first stroke every triangle with its own color (width 2,
    // round joins) to cover the antialiasing gaps along shared edges — a
    // fill-only pass leaves hard hairline borders between triangles — then
    // fill all triangles on top, so only the seams keep the stroke color.
    ctx.lineJoin = 'round';
    for (let t = 0; t < shapes.length; t++) {
        const s = shapes[t];
        ctx.strokeStyle = s.css;
        ctx.lineWidth = 2;
        ctx.beginPath();
        ctx.moveTo(s.path[0], s.path[1]);
        ctx.lineTo(s.path[2], s.path[3]);
        ctx.lineTo(s.path[4], s.path[5]);
        ctx.closePath();
        ctx.stroke();
    }
    for (let t = 0; t < shapes.length; t++) {
        const s = shapes[t];
        ctx.fillStyle = s.css;
        ctx.beginPath();
        ctx.moveTo(s.path[0], s.path[1]);
        ctx.lineTo(s.path[2], s.path[3]);
        ctx.lineTo(s.path[4], s.path[5]);
        ctx.closePath();
        ctx.fill();
    }
})();
