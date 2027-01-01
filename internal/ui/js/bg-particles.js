/**
 * @file Background particles: a hand-written vanilla canvas engine
 * mimicking tsparticles v3.9.1 (frame loop, retina scaling, movers,
 * updaters, emitters, links, hover-repulse/click-pause) for the old
 * app's nine definitions — JS libraries are forbidden in this port. The
 * shell renders <canvas class="bg-effect bg-particles"
 * data-particles="NAME">; NAME picks the definition below. Wrapper
 * options: pauseOnBlur, pauseOnOutsideViewport, fpsLimit 30,
 * detectRetina.
 */
(function() {
    'use strict';

    const canvas = document.querySelector('canvas.bg-particles');

    if (!canvas) {
        return;
    }

    /**
     * The nine particle definitions (from the old app's
     * src/lib/backgrounds/particles/definitions/), keyed by the
     * data-particles name. v2-only option keys are ignored, as tsparticles
     * 3.9.1 ignores them; user deviations from the old JSONs are marked
     * inline.
     * @type {Object<string, Object>}
     */
    const CONFIGS = {
        bubbles: {
            emitters: {
                direction: 'top',
                size: { width: 100, height: 0 },
                position: { x: 50, y: 100 },
                rate: { delay: 0.5, quantity: 2 }
            },
            particles: {
                number: { value: 0, density: { enable: true, valueArea: 800 } },
                color: { value: '#ffffff' },
                shape: { type: 'circle' },
                opacity: { value: { min: 0, max: 0.5 } },
                size: {
                    value: 20,
                    random: false,
                    anim: {
                        enable: true,
                        speed: 5,
                        size_min: 5,
                        sync: true,
                        startValue: 'min',
                        destroy: 'max'
                    }
                },
                move: {
                    enable: true,
                    speed: 5,
                    direction: 'none',
                    random: false,
                    straight: false,
                    outModes: { default: 'destroy' }
                }
            },
            interactivity: {
                detectsOn: 'canvas',
                events: {
                    onHover: { enable: true, mode: 'repulse' },
                    onClick: { enable: true, mode: 'pause' },
                    resize: true
                }
            }
        },
        circles: {
            interactivity: {
                detectsOn: 'canvas',
                events: {
                    onHover: {
                        enable: true,
                        mode: 'repulse',
                        parallax: { enable: false, force: 1, smooth: 1 }
                    },
                    onClick: { enable: true, mode: 'pause' },
                    resize: true
                }
            },
            particles: {
                number: { value: 80, density: { enable: true, area: 800 } },
                color: { value: '#ffffff' },
                shape: { type: 'circle' },
                opacity: { value: { min: 0, max: 0.5 } },
                size: {
                    value: { min: 10, max: 25 },
                    random: { enable: true, minimumValue: 10 }
                },
                move: {
                    enable: true,
                    speed: 0.5,
                    direction: 'none',
                    random: false,
                    straight: false
                }
            }
        },
        drizzle: {
            emitters: {
                direction: 'bottom',
                size: { width: 100, height: 0 },
                position: { x: 50, y: 0 },
                rate: { delay: 0.5, quantity: 20 }
            },
            particles: {
                number: { value: 0 },
                color: { value: '#0000ff' },
                shape: {
                    type: 'square',
                    options: {
                        square: {
                            fill: true,
                            particles: {
                                stroke: {
                                    color: { value: ['#ccf', '#ddf', '#eef', '#fff'] },
                                    width: 1
                                }
                            }
                        }
                    }
                },
                opacity: { value: { min: 0.5, max: 0.9 } },
                size: { value: { min: 0.1, max: 0.9 }, random: true },
                move: {
                    enable: true,
                    // user decision (natural + relaxing): slow varied fall
                    // speeds, nearly vertical with a slight slant, instead of
                    // 10-30 straight down
                    speed: { min: 2, max: 6 },
                    direction: 'bottom',
                    random: true,
                    straight: false,
                    angle: { value: 10, offset: 0 },
                    outModes: { default: 'destroy' }
                }
            },
            interactivity: {
                detectsOn: 'canvas',
                events: {
                    onHover: { enable: true, mode: 'repulse' },
                    onClick: { enable: true, mode: 'pause' },
                    resize: true
                },
                modes: { repulse: { distance: 75, duration: 1 } }
            }
        },
        leaves: {
            particles: {
                shape: {
                    type: 'emoji',
                    options: { emoji: { value: '🍂' } }
                },
                life: { duration: { value: 0 } },
                number: { value: 200, max: 0, density: { enable: true } },
                move: {
                    gravity: { enable: false },
                    decay: 0,
                    direction: 'bottom',
                    speed: 1,
                    outModes: 'out'
                },
                size: { value: 12 },
                opacity: { value: 1, animation: { enable: false } },
                rotate: {
                    value: { min: 0, max: 180 },
                    direction: 'random',
                    move: true,
                    animation: { enable: true, speed: 10 }
                },
                tilt: {
                    direction: 'random',
                    enable: true,
                    move: true,
                    value: { min: 0, max: 180 },
                    animation: { enable: true, speed: 30 }
                },
                roll: {
                    darken: { enable: true, value: 30 },
                    enlighten: { enable: true, value: 30 },
                    enable: true,
                    mode: 'both',
                    speed: { min: 1, max: 25 }
                },
                wobble: {
                    distance: 10,
                    enable: true,
                    move: true,
                    speed: { min: -15, max: 1 }
                }
            },
            interactivity: {
                detectsOn: 'canvas',
                events: {
                    onHover: { enable: true, mode: 'repulse' },
                    onClick: { enable: true, mode: 'pause' },
                    resize: true
                },
                modes: { repulse: { distance: 100, duration: 0.4 } }
            }
        },
        rain: {
            emitters: {
                direction: 'bottom',
                size: { width: 100, height: 0 },
                position: { x: 50, y: 0 },
                rate: { delay: 0.1, quantity: 20 }
            },
            particles: {
                number: { value: 0 },
                color: { value: '#0000ff' },
                shape: {
                    type: 'emoji',
                    options: { emoji: { value: '💧' } }
                },
                opacity: { value: { min: 0.5, max: 0.9 } },
                // user decision: varied drop sizes (v3 ignores size.random)
                size: { value: { min: 3, max: 6 } },
                move: {
                    enable: true,
                    // user decision (natural + relaxing): slower varied fall
                    // speeds, mostly vertical with a slight slant, instead of
                    // one fast straight-down speed
                    speed: { min: 6, max: 14 },
                    direction: 'bottom',
                    random: false,
                    straight: false,
                    angle: { value: 15, offset: 0 },
                    outModes: { default: 'destroy' }
                }
            },
            interactivity: {
                detectsOn: 'canvas',
                events: {
                    onHover: { enable: true, mode: 'repulse' },
                    onClick: { enable: true, mode: 'pause' },
                    resize: true
                },
                modes: { repulse: { distance: 75, duration: 1 } }
            }
        },
        snow: {
            emitters: {
                direction: 'bottom',
                size: { width: 100, height: 0 },
                position: { x: 50, y: 0 },
                rate: { delay: 0.1, quantity: 2 }
            },
            particles: {
                number: { value: 0, density: { enable: true, valueArea: 800 } },
                color: { value: '#ffffff' },
                shape: { type: 'circle' },
                // user decision (natural look): varied flake sizes and
                // opacities — the old fixed size 20 plus the v2-only anim keys
                // (inert in tsparticles v3) rendered every flake as the same
                // huge soft circle
                opacity: { value: { min: 0.4, max: 0.9 } },
                size: { value: { min: 2, max: 8 } },
                move: {
                    enable: true,
                    // user decision: slow fall, mostly top-to-bottom with a
                    // slight slant (old app: direction "none" = random angles)
                    speed: 2,
                    direction: 'bottom',
                    random: false,
                    straight: false,
                    angle: { value: 20, offset: 0 },
                    outModes: { default: 'destroy' }
                },
                // gentle sideways flutter while falling
                wobble: { enable: true, distance: 6, speed: { min: -2, max: 2 }, move: true }
            },
            interactivity: {
                detectsOn: 'canvas',
                events: {
                    onHover: { enable: true, mode: 'repulse' },
                    onClick: { enable: true, mode: 'pause' },
                    resize: true
                },
                // user decision: smaller repulse radius for the small snowflakes
                modes: { repulse: { distance: 75, duration: 0.4 } }
            }
        },
        squares: {
            emitters: {
                direction: 'none',
                // user decision: spawn across the whole canvas, not only the
                // exact center — the canvas paints below the tiles, so a
                // center-only emitter stayed hidden behind the tile grid
                size: { width: 100, height: 100 },
                position: { x: 50, y: 50 },
                rate: { delay: 0.1, quantity: 1 }
            },
            particles: {
                number: { value: 0 },
                // user decision (more contrast): deeper, more saturated hues —
                // still muted, not pure primaries — and no white (invisible on
                // the light theme background). The stroke has no own color, so
                // it falls back to the particle color — fill and border always
                // share one base color per square
                color: { value: ['#f06595', '#845ef7', '#40c057', '#fab005', '#e64980', '#22b8cf', '#ff922b', '#5c7cfa'] },
                shape: {
                    type: 'square',
                    options: {
                        square: {
                            fill: true,
                            particles: {
                                stroke: {
                                    width: 1
                                }
                            }
                        }
                    }
                },
                // user decision: clearly visible instead of 0.01-0.3
                opacity: { value: { min: 0.3, max: 0.9 }, random: true },
                // user decision: squares rotate while drifting
                rotate: {
                    value: 0,
                    random: true,
                    direction: 'random',
                    animation: { enable: true, speed: 10, sync: false }
                },
                // user decision: squares also skew (tilt) while drifting
                tilt: {
                    enable: true,
                    value: { min: 0, max: 180 },
                    direction: 'random',
                    animation: { enable: true, speed: 10, sync: false },
                    move: true
                },
                // user decision: squares can grow much bigger, pulsing between
                // min and max
                size: {
                    value: { min: 2, max: 20 },
                    animation: { enable: true, speed: 2, sync: false },
                    random: true
                },
                move: {
                    enable: true,
                    // user decision: slow drift (back to the old speed 1)
                    speed: 1,
                    direction: 'none',
                    random: true,
                    straight: false,
                    outModes: { default: 'destroy' }
                }
            },
            interactivity: {
                detectsOn: 'canvas',
                events: {
                    onHover: { enable: true, mode: 'repulse' },
                    onClick: { enable: true, mode: 'pause' },
                    resize: true
                }
            }
        },
        stars: {
            emitters: {
                direction: 'none',
                // user decision: spawn across the whole canvas, not only the
                // exact center — the canvas paints below the tiles, so a
                // center-only emitter stayed hidden behind the tile grid
                size: { width: 100, height: 100 },
                position: { x: 50, y: 50 },
                rate: { delay: 0.1, quantity: 1 }
            },
            particles: {
                number: { value: 0, density: { enable: true, valueArea: 800 } },
                color: { value: '#ffffff' },
                shape: { type: 'star', polygon: { sides: 7 } },
                opacity: { value: { min: 0, max: 0.5 } },
                size: { value: { min: 1, max: 7 }, random: true },
                move: {
                    enable: true,
                    // user decision: slower drift (old app: speed 5)
                    speed: 2,
                    direction: 'none',
                    random: false,
                    size: true,
                    straight: true,
                    outModes: { default: 'destroy' }
                }
            },
            interactivity: {
                detectsOn: 'canvas',
                events: {
                    // user decision: stars react to the mouse — repulse
                    onHover: { enable: true, mode: 'repulse' },
                    onClick: { enable: true, mode: 'pause' },
                    resize: true
                },
                modes: { repulse: { distance: 120, duration: 0.4 } }
            }
        },
        triangles: {
            interactivity: {
                detectsOn: 'canvas',
                events: {
                    onHover: {
                        enable: true,
                        mode: 'repulse',
                        parallax: { enable: true, force: 100, smooth: 100 }
                    },
                    onClick: { enable: true, mode: 'pause' },
                    resize: true
                }
            },
            particles: {
                number: { value: 80, density: { enable: true, valueArea: 800 } },
                color: { value: '#ffffff' },
                shape: { type: 'circle' },
                opacity: { value: { min: 0.1, max: 0.5 } },
                size: { value: 3, random: true },
                links: {
                    enable: true,
                    distance: 100,
                    color: '#ffffff',
                    opacity: 0.4,
                    width: 1
                },
                move: {
                    enable: true,
                    speed: 1,
                    direction: 'none',
                    random: false,
                    straight: true
                }
            }
        }
    };

    const def = CONFIGS[canvas.getAttribute('data-particles') || ''];

    if (!def) {
        return;
    }

    const DOUBLE_PI = Math.PI * 2;
    const FPS_LIMIT = 30;
    const DENSITY_DEFAULT_WIDTH = 1920;
    const DENSITY_DEFAULT_HEIGHT = 1080;
    const DEFAULT_FONT = '"Twemoji Mozilla", Apple Color Emoji, "Segoe UI Emoji", "Noto Color Emoji", "EmojiOne Color"';

    function getRandom() {
        return Math.min(Math.max(Math.random(), 0), 1 - Number.EPSILON);
    }

    function clamp(num, min, max) {
        return Math.min(Math.max(num, min), max);
    }

    function rangeMin(v) {
        return typeof v === 'number' ? v : v.min;
    }

    function rangeMax(v) {
        return typeof v === 'number' ? v : v.max;
    }

    /**
     * @param {number|{min: number, max: number}} r - range or number
     * @returns {number} random float in [min, max] (degenerate ranges
     * yield [0, max])
     */
    function randomInRange(r) {
        const max = rangeMax(r);
        let min = rangeMin(r);
        if (max === min) {
            min = 0;
        }
        return getRandom() * (max - min) + min;
    }

    function rangeValue(v) {
        return typeof v === 'number' ? v : randomInRange(v);
    }

    function degToRad(d) {
        return d * Math.PI / 180;
    }

    /**
     * @param {string} hex - hex color string
     * @returns {Object|null} {r, g, b} in 0..255, or null if not hex
     */
    function hexToRgb(hex) {
        if (typeof hex !== 'string' || hex.charAt(0) !== '#') {
            return null;
        }
        let h = hex.substring(1);
        if (h.length === 3 || h.length === 4) {
            h = h.charAt(0) + h.charAt(0) + h.charAt(1) + h.charAt(1) + h.charAt(2) + h.charAt(2) +
                (h.length === 4 ? h.charAt(3) + h.charAt(3) : '');
        }
        if (h.length < 6) {
            return null;
        }
        return {
            r: parseInt(h.substring(0, 2), 16),
            g: parseInt(h.substring(2, 4), 16),
            b: parseInt(h.substring(4, 6), 16)
        };
    }

    /**
     * @param {Object} color - {r, g, b} in 0..255
     * @returns {Object} {h: 0..360, s: 0..100, l: 0..100}
     */
    function rgbToHsl(color) {
        const r1 = color.r / 255;
        const g1 = color.g / 255;
        const b1 = color.b / 255;
        const max = Math.max(r1, g1, b1);
        const min = Math.min(r1, g1, b1);
        const res = { h: 0, l: (max + min) * 0.5, s: 0 };
        if (max !== min) {
            res.s = res.l < 0.5 ? (max - min) / (max + min) : (max - min) / (2 - max - min);
            if (r1 === max) {
                res.h = (g1 - b1) / (max - min);
            } else if (g1 === max) {
                res.h = 2 + (b1 - r1) / (max - min);
            } else {
                res.h = 4 + (r1 - g1) / (max - min);
            }
        }
        res.l *= 100;
        res.s *= 100;
        res.h *= 60;
        if (res.h < 0) {
            res.h += 360;
        }
        if (res.h >= 360) {
            res.h -= 360;
        }
        return res;
    }

    /**
     * Unwraps a color option value; arrays yield a random entry per
     * particle (reduceDuplicates=false).
     * @param {*} value - number/string/array/{value: ...}
     * @returns {*} the picked value
     */
    function pickColorValue(value) {
        let v = value;
        if (v && typeof v === 'object' && !Array.isArray(v) && typeof v.value !== 'undefined') {
            v = v.value;
        }
        if (Array.isArray(v)) {
            return v[Math.floor(getRandom() * v.length) % v.length];
        }
        return v;
    }

    /**
     * @param {*} value - color option value
     * @returns {Object} picked color as {h, s, l}; white when unparseable
     */
    function colorToHsl(value) {
        const rgb = hexToRgb(pickColorValue(value));
        return rgb ? rgbToHsl(rgb) : { h: 0, s: 0, l: 100 };
    }

    function hslStyle(color, opacity) {
        return 'hsla(' + color.h + ', ' + color.s + '%, ' + color.l + '%, ' +
            (opacity === undefined || opacity === null ? 1 : opacity) + ')';
    }

    function rgbStyle(color, opacity) {
        return 'rgba(' + color.r + ', ' + color.g + ', ' + color.b + ', ' +
            (opacity === undefined || opacity === null ? 1 : opacity) + ')';
    }

    function toArray(v) {
        if (v === undefined || v === null) {
            return [];
        }
        return Array.isArray(v) ? v : [v];
    }

    // ---- options resolution (tsparticles 3.9.1 defaults + load) ----

    const pOpts = def.particles || {};
    const numberOpt = pOpts.number || {};
    const densityOpt = numberOpt.density || {};
    const densityEnable = densityOpt.enable === true;
    const densityW = typeof densityOpt.width === 'number' ? densityOpt.width : DENSITY_DEFAULT_WIDTH;
    const densityH = typeof densityOpt.height === 'number' ? densityOpt.height : DENSITY_DEFAULT_HEIGHT;
    const numberValue = typeof numberOpt.value === 'number' ? numberOpt.value : 0;
    const numberLimit = numberOpt.limit && typeof numberOpt.limit.value === 'number' ? numberOpt.limit.value : 0;

    const colorOpt = pOpts.color || {};
    const shapeOpt = pOpts.shape || {};
    let shapeType = shapeOpt.type || 'circle';
    if (Array.isArray(shapeType)) {
        shapeType = shapeType[0];
    }
    const shapeData = (shapeOpt.options && shapeOpt.options[shapeType]) || {};
    const shapeFill = typeof shapeData.fill === 'boolean' ? shapeData.fill :
        (typeof shapeOpt.fill === 'boolean' ? shapeOpt.fill : true);
    const shapeClose = typeof shapeData.close === 'boolean' ? shapeData.close :
        (typeof shapeOpt.close === 'boolean' ? shapeOpt.close : true);
    const shapeParticles = shapeData.particles || null;

    const opacityOpt = pOpts.opacity || {};
    const opacityValue = typeof opacityOpt.value !== 'undefined' ? opacityOpt.value : 1;
    const opacityAnim = opacityOpt.animation || {};

    const sizeOpt = pOpts.size || {};
    const sizeValue = typeof sizeOpt.value !== 'undefined' ? sizeOpt.value : 3;
    const sizeAnim = sizeOpt.animation || {};

    const moveOpt = pOpts.move || {};
    const moveDirectionRaw = moveOpt.direction;
    const move = {
        enable: moveOpt.enable === true,
        speed: typeof moveOpt.speed !== 'undefined' ? moveOpt.speed : 2,
        straight: moveOpt.straight === true,
        random: moveOpt.random === true,
        decay: typeof moveOpt.decay !== 'undefined' ? moveOpt.decay : 0,
        drift: typeof moveOpt.drift !== 'undefined' ? moveOpt.drift : 0,
        angleValue: typeof moveOpt.angle === 'number' ? moveOpt.angle :
            (moveOpt.angle && typeof moveOpt.angle.value !== 'undefined' ? moveOpt.angle.value : 90),
        angleOffset: moveOpt.angle && typeof moveOpt.angle.offset !== 'undefined' ? moveOpt.angle.offset : 0,
        size: moveOpt.size === true,
        warp: moveOpt.warp === true,
        gravity: {
            enable: moveOpt.gravity && moveOpt.gravity.enable === true,
            acceleration: moveOpt.gravity && typeof moveOpt.gravity.acceleration === 'number' ? moveOpt.gravity.acceleration : 9.81,
            inverse: moveOpt.gravity && moveOpt.gravity.inverse === true,
            maxSpeed: moveOpt.gravity && typeof moveOpt.gravity.maxSpeed === 'number' ? moveOpt.gravity.maxSpeed : 50
        }
    };
    const outModesRaw = typeof moveOpt.outModes === 'string' ? { default: moveOpt.outModes } : (moveOpt.outModes || {});
    const outModeDefault = typeof outModesRaw.default !== 'undefined' ? outModesRaw.default : 'out';
    const outModes = {
        default: outModeDefault,
        bottom: outModesRaw.bottom ?? outModeDefault,
        left: outModesRaw.left ?? outModeDefault,
        right: outModesRaw.right ?? outModeDefault,
        top: outModesRaw.top ?? outModeDefault
    };

    const rotateOpt = pOpts.rotate || null;
    const tiltOpt = pOpts.tilt || null;
    const rollOpt = pOpts.roll || null;
    const wobbleOpt = pOpts.wobble || null;
    const linksOpt = pOpts.links || null;

    const interactivityOpt = def.interactivity || {};
    const eventsOpt = interactivityOpt.events || {};
    const hoverEv = eventsOpt.onHover || {};
    const clickEv = eventsOpt.onClick || {};
    const modesOpt = interactivityOpt.modes || {};
    const repulseMode = modesOpt.repulse || {};
    const parallaxOpt = hoverEv.parallax || {};
    const resizeEv = eventsOpt.resize;
    const resizeEnabled = resizeEv !== undefined && resizeEv !== false;
    const resizeDelay = (typeof resizeEv === 'object' && typeof resizeEv.delay === 'number' ? resizeEv.delay : 0.5) * 1000;

    const hoverEnabled = hoverEv.enable === true;
    const hoverModes = toArray(hoverEv.mode);
    const clickEnabled = clickEv.enable === true;
    const clickModes = toArray(clickEv.mode);
    // user decision: default repulse radius 150 instead of the tsparticles
    // default 200 (configs with an explicit modes.repulse.distance keep it)
    const repulseDistance = typeof repulseMode.distance === 'number' ? repulseMode.distance : 150;
    const repulseFactor = typeof repulseMode.factor === 'number' ? repulseMode.factor : 100;
    const repulseSpeed = typeof repulseMode.speed === 'number' ? repulseMode.speed : 1;
    const repulseMaxSpeed = typeof repulseMode.maxSpeed === 'number' ? repulseMode.maxSpeed : 50;
    const parallax = {
        enable: parallaxOpt.enable === true,
        force: typeof parallaxOpt.force === 'number' ? parallaxOpt.force : 2,
        smooth: typeof parallaxOpt.smooth === 'number' ? parallaxOpt.smooth : 10
    };

    const rotateEnabled = !!(rotateOpt && (rotateOpt.value || (rotateOpt.animation && rotateOpt.animation.enable === true)));

    // ---- engine state ----

    let ratio = 1;
    let ctx = null;
    let cssW = 0;
    let cssH = 0;
    let size = { width: 0, height: 0 };
    let particles = [];
    let limitValue = 0;
    let resizeFactor = null;
    let rafHandle = 0;
    let lastFrameTime;
    let paused = false;
    let pageHidden = false;
    let resizeTimer = 0;
    let resizeObserver = null;
    let intersectionObserver = null;
    const mouse = { position: null, status: '', clicking: false };
    const emojiCache = new Map();

    const emitterDefs = def.emitters ? (Array.isArray(def.emitters) ? def.emitters : [def.emitters]) : [];
    const emitters = emitterDefs.map((e) => ({
        def: e,
        direction: e.direction,
        emitDelay: rangeValue(e.rate && typeof e.rate.delay !== 'undefined' ? e.rate.delay : 0.1) * 1000,
        quantity: e.rate && typeof e.rate.quantity !== 'undefined' ? e.rate.quantity : 1,
        currentEmitDelay: 0,
        first: true,
        position: { x: 0, y: 0 },
        esize: { width: 0, height: 0 }
    }));

    /**
     * Computes the emitter's absolute spawn position/size from its
     * percentage options and the canvas size.
     * @param {Object} e - emitter state
     */
    function calcEmitterGeometry(e) {
        const posOpt = e.def.position || {};
        const sizeOptE = e.def.size || {};
        e.position = {
            x: (typeof posOpt.x === 'number' ? posOpt.x : getRandom() * 100) * size.width / 100,
            y: (typeof posOpt.y === 'number' ? posOpt.y : getRandom() * 100) * size.height / 100
        };
        e.esize = {
            width: (typeof sizeOptE.width === 'number' ? sizeOptE.width : 0) / 100 * size.width,
            height: (typeof sizeOptE.height === 'number' ? sizeOptE.height : 0) / 100 * size.height
        };
    }

    /**
     * initParticleNumericAnimationValue with pxRatio.
     * @param {number|{min: number, max: number}} valueOpt - base value
     * @param {Object} animOpt - animation options
     * @param {number} pxRatio - retina ratio
     * @returns {Object} animation state
     */
    function initAnimValue(valueOpt, animOpt, pxRatio) {
        const res = {
            delayTime: rangeValue(animOpt.delay ?? 0) * 1000,
            enable: animOpt.enable === true,
            value: rangeValue(valueOpt) * pxRatio,
            max: rangeMax(valueOpt) * pxRatio,
            min: rangeMin(valueOpt) * pxRatio,
            loops: 0,
            maxLoops: rangeValue(animOpt.count ?? 0),
            time: 0
        };
        if (res.enable) {
            res.decay = 1 - rangeValue(animOpt.decay ?? 0);
            const mode = animOpt.mode ?? 'auto';
            if (mode === 'increase' || mode === 'decrease') {
                res.status = mode === 'increase' ? 'increasing' : 'decreasing';
            } else if (mode === 'random') {
                res.status = getRandom() >= 0.5 ? 'increasing' : 'decreasing';
            }
            const auto = mode === 'auto';
            const sv = animOpt.startValue ?? 'random';
            if (sv === 'min') {
                res.value = res.min;
                if (auto) {
                    res.status = 'increasing';
                }
            } else if (sv === 'max') {
                res.value = res.max;
                if (auto) {
                    res.status = 'decreasing';
                }
            } else {
                res.value = randomInRange(res);
                if (auto) {
                    res.status = getRandom() >= 0.5 ? 'increasing' : 'decreasing';
                }
            }
        }
        return res;
    }

    /**
     * updateAnimation: ping-pong or wrap at min/max, velocity decay,
     * optional destroy at a bound, clamp.
     * @param {Object} p - particle (may be destroyed)
     * @param {Object} data - animation state from initAnimValue
     * @param {boolean} changeDirection - ping-pong vs wrap
     * @param {string} destroyType - 'max'/'min'/'none'
     * @param {Object} delta - {value, factor}
     */
    function updateAnimation(p, data, changeDirection, destroyType, delta) {
        if (p.destroyed || !data || !data.enable) {
            return;
        }
        if (data.maxLoops > 0 && data.loops > data.maxLoops) {
            return;
        }
        if (data.delayTime > 0 && data.time < data.delayTime) {
            data.time += delta.value;
            if (data.time < data.delayTime) {
                return;
            }
        }
        const velocity = (data.velocity || 0) * delta.factor;
        const min = data.min;
        const max = data.max;
        const up = data.status === 'increasing';
        if (up ? data.value >= max : data.value <= min) {
            if (changeDirection) {
                data.status = up ? 'decreasing' : 'increasing';
            } else {
                data.value += up ? -max : max;
            }
            data.loops = (data.loops || 0) + 1;
        } else {
            data.value += up ? velocity : -velocity;
        }
        const decay = data.decay === undefined ? 1 : data.decay;
        if (data.velocity && decay !== 1) {
            data.velocity *= decay;
        }
        if (destroyType === 'max' && data.value >= max) {
            p.destroyed = true;
        } else if (destroyType === 'min' && data.value <= min) {
            p.destroyed = true;
        }
        if (!p.destroyed) {
            data.value = clamp(data.value, min, max);
        }
    }

    /**
     * Named move directions as radians (move.center defaults to the
     * canvas center).
     * @type {Object<string, number>}
     */
    const DIRECTION_ANGLES = {
        top: -Math.PI / 2,
        topRight: -Math.PI / 4,
        right: 0,
        bottomRight: Math.PI / 4,
        bottom: Math.PI / 2,
        bottomLeft: 3 * Math.PI / 4,
        left: Math.PI,
        topLeft: -3 * Math.PI / 4
    };

    /**
     * @param {string|number} direction - named direction, 'inside',
     * 'outside', or degrees
     * @param {Object} position - {x, y}
     * @returns {number} angle in radians ('none' = random)
     */
    function directionAngle(direction, position) {
        if (typeof DIRECTION_ANGLES[direction] !== 'undefined') {
            return DIRECTION_ANGLES[direction];
        }
        const center = { x: size.width / 2, y: size.height / 2 };
        if (direction === 'inside') {
            return Math.atan2(center.y - position.y, center.x - position.x);
        }
        if (direction === 'outside') {
            return Math.atan2(position.y - center.y, position.x - center.x);
        }
        return getRandom() * DOUBLE_PI;
    }

    /**
     * Rasterizes the emoji glyph into an offscreen canvas (cached per
     * emoji+font) and stores it on p.emojiImage.
     * @param {Object} p - particle with emojiValue set
     */
    function renderEmojiImage(p) {
        const value = p.emojiValue;
        const font = typeof shapeData.font === 'string' ? shapeData.font : DEFAULT_FONT;
        const key = value + '_' + font;
        if (emojiCache.has(key)) {
            p.emojiImage = emojiCache.get(key);
            return;
        }
        const maxSize = rangeMax(p.size.value);
        const padding = (typeof shapeData.padding === 'number' ? shapeData.padding : 0) * 2;
        const fullSize = maxSize + padding;
        const canvasSize = fullSize * 2;
        const off = document.createElement('canvas');
        off.width = canvasSize;
        off.height = canvasSize;
        const c2 = off.getContext('2d');
        if (c2) {
            c2.font = '400 ' + maxSize * 2 + 'px ' + font;
            c2.textBaseline = 'middle';
            c2.textAlign = 'center';
            c2.fillText(value, fullSize, fullSize);
        }
        emojiCache.set(key, off);
        p.emojiImage = off;
    }

    /**
     * Creates and appends a particle from the current options; enforces
     * the particle limit by dropping the oldest.
     * @param {Object|null} position - {x, y} spawn position, null = random
     * @param {string|number|null} emitterDirection - emitter's direction
     */
    function addParticle(position, emitterDirection) {
        if (limitValue > 0) {
            const countToRemove = particles.length + 1 - limitValue;
            if (countToRemove > 0) {
                particles.splice(0, Math.ceil(countToRemove));
            }
        }
        const p = {
            position: position ? { x: position.x, y: position.y } : { x: getRandom() * size.width, y: getRandom() * size.height },
            initialPosition: null,
            velocity: { x: 0, y: 0 },
            offset: { x: 0, y: 0 },
            destroyed: false,
            links: []
        };
        p.initialPosition = { x: p.position.x, y: p.position.y };

        p.size = initAnimValue(sizeValue, sizeAnim, ratio);
        if (sizeAnim.enable === true) {
            p.size.velocity = rangeValue(sizeAnim.speed ?? 5) * ratio / 100;
            if (!sizeAnim.sync) {
                p.size.velocity *= getRandom();
            }
        }

        p.opacity = initAnimValue(opacityValue, opacityAnim, 1);
        if (opacityAnim.enable === true) {
            p.opacity.velocity = rangeValue(opacityAnim.speed ?? 2) / 100;
            if (!opacityAnim.sync) {
                p.opacity.velocity *= getRandom();
            }
        }

        p.color = colorToHsl(typeof colorOpt.value !== 'undefined' ? colorOpt.value : '#fff');
        const strokeSrc = shapeParticles && shapeParticles.stroke ? shapeParticles.stroke : pOpts.stroke;
        if (strokeSrc) {
            p.strokeWidth = rangeValue(strokeSrc.width ?? 0) * ratio;
            p.strokeOpacity = rangeValue(typeof strokeSrc.opacity !== 'undefined' ? strokeSrc.opacity : 1);
            p.strokeColor = typeof strokeSrc.color !== 'undefined' ? colorToHsl(strokeSrc.color) : p.color;
        } else {
            p.strokeWidth = 0;
            p.strokeOpacity = 1;
            p.strokeColor = null;
        }

        p.shape = shapeType;
        p.shapeFill = shapeFill;
        p.shapeClose = shapeClose;
        p.sides = Math.round(rangeValue(typeof shapeData.sides !== 'undefined' ? shapeData.sides : 5));
        p.starInset = rangeValue(typeof shapeData.inset !== 'undefined' ? shapeData.inset : 2);
        if (shapeType === 'emoji') {
            p.emojiValue = pickColorValue(shapeData.value);
            renderEmojiImage(p);
        }

        // tsparticles v3 EmitterInstance sets the emitted particles'
        // move.direction from the emitter's direction (??=), overriding the
        // container-wide move.direction — so emitter direction wins here
        const direction = typeof emitterDirection !== 'undefined' && emitterDirection !== null ? emitterDirection :
            (typeof moveDirectionRaw !== 'undefined' && moveDirectionRaw !== null ? moveDirectionRaw : 'none');
        let angle = typeof direction === 'number' ? degToRad(direction) : directionAngle(direction, p.position);
        if (!move.straight) {
            const rad = degToRad(rangeValue(move.angleValue));
            const radOffset = degToRad(rangeValue(move.angleOffset));
            const left = radOffset - rad / 2;
            const right = radOffset + rad / 2;
            angle += randomInRange({ min: Math.min(left, right), max: Math.max(left, right) });
        }
        let length = 1;
        if (move.random && typeof move.speed === 'number') {
            length *= getRandom();
        }
        p.velocity = { x: Math.cos(angle) * length, y: Math.sin(angle) * length };
        p.moveSpeed = rangeValue(move.speed) * ratio;
        p.moveDecay = 1 - rangeValue(move.decay);
        p.moveDrift = rangeValue(move.drift) * ratio;

        p.rotation = 0;
        if (rotateOpt) {
            p.rotate = {
                enable: !!(rotateOpt.animation && rotateOpt.animation.enable),
                value: degToRad(rangeValue(rotateOpt.value ?? 0)),
                min: 0,
                max: DOUBLE_PI
            };
            let rdir = rotateOpt.direction ?? 'clockwise';
            if (rdir === 'random') {
                rdir = getRandom() >= 0.5 ? 'counterClockwise' : 'clockwise';
            }
            p.rotate.status = rdir === 'counterClockwise' ? 'decreasing' : 'increasing';
            const ra = rotateOpt.animation || {};
            if (ra.enable === true) {
                p.rotate.decay = 1 - rangeValue(ra.decay ?? 0);
                p.rotate.velocity = rangeValue(ra.speed ?? 0) / 360;
                if (!ra.sync) {
                    p.rotate.velocity *= getRandom();
                }
            }
            p.rotation = p.rotate.value;
        }

        if (tiltOpt && tiltOpt.enable === true) {
            p.tilt = {
                value: degToRad(rangeValue(tiltOpt.value ?? 0)),
                min: 0,
                max: DOUBLE_PI,
                sinDirection: getRandom() >= 0.5 ? 1 : -1,
                cosDirection: getRandom() >= 0.5 ? 1 : -1
            };
            let tdir = tiltOpt.direction ?? 'clockwise';
            if (tdir === 'random') {
                tdir = getRandom() >= 0.5 ? 'counterClockwise' : 'clockwise';
            }
            p.tilt.status = tdir === 'counterClockwise' ? 'decreasing' : 'increasing';
            const ta = tiltOpt.animation || {};
            if (ta.enable === true) {
                p.tilt.decay = 1 - rangeValue(ta.decay ?? 0);
                p.tilt.velocity = rangeValue(ta.speed ?? 0) / 360;
                if (!ta.sync) {
                    p.tilt.velocity *= getRandom();
                }
            }
        }

        if (rollOpt && rollOpt.enable === true) {
            const rmode = rollOpt.mode ?? 'vertical';
            p.roll = {
                horizontal: rmode === 'horizontal' || rmode === 'both',
                vertical: rmode === 'vertical' || rmode === 'both',
                angle: getRandom() * DOUBLE_PI,
                speed: rangeValue(rollOpt.speed ?? 25) / 360
            };
            const darken = rollOpt.darken || {};
            const enlighten = rollOpt.enlighten || {};
            if (darken.enable === true && enlighten.enable === true) {
                if (getRandom() >= 0.5) {
                    p.rollAlter = { type: 'darken', value: rangeValue(darken.value ?? 0) };
                } else {
                    p.rollAlter = { type: 'enlighten', value: rangeValue(enlighten.value ?? 0) };
                }
            } else if (darken.enable === true) {
                p.rollAlter = { type: 'darken', value: rangeValue(darken.value ?? 0) };
            } else if (enlighten.enable === true) {
                p.rollAlter = { type: 'enlighten', value: rangeValue(enlighten.value ?? 0) };
            }
        }

        if (wobbleOpt && wobbleOpt.enable === true) {
            const wsp = wobbleOpt.speed;
            let angleSpeed = 50;
            let moveSpeedW = 10;
            if (typeof wsp === 'number') {
                angleSpeed = wsp;
            } else if (wsp && typeof wsp === 'object' && typeof wsp.min !== 'undefined') {
                angleSpeed = rangeValue(wsp);
            } else if (wsp && typeof wsp === 'object') {
                angleSpeed = rangeValue(typeof wsp.angle !== 'undefined' ? wsp.angle : 50);
                moveSpeedW = rangeValue(typeof wsp.move !== 'undefined' ? wsp.move : 10);
            }
            p.wobble = {
                angle: getRandom() * DOUBLE_PI,
                angleSpeed: angleSpeed / 360,
                moveSpeed: moveSpeedW / 10
            };
            p.wobbleDistance = rangeValue(wobbleOpt.distance ?? 5) * ratio;
        }

        if (linksOpt && linksOpt.enable === true) {
            p.linksDistance = rangeValue(linksOpt.distance ?? 100) * ratio;
            p.linksWidth = rangeValue(linksOpt.width ?? 1) * ratio;
            p.linksOpacity = typeof linksOpt.opacity !== 'undefined' ? linksOpt.opacity : 1;
            p.linksColor = hexToRgb(pickColorValue(typeof linksOpt.color !== 'undefined' ? linksOpt.color : '#fff'));
        }

        particles.push(p);
    }

    /**
     * @returns {number} canvas area over the reference density area
     * (1 when density is disabled)
     */
    function densityFactor() {
        if (!densityEnable) {
            return 1;
        }
        return (canvas.width * canvas.height) / (densityH * densityW * ratio * ratio);
    }

    function setDensity() {
        const factor = densityFactor();
        const limit = numberLimit > 0 ? numberLimit : numberValue;
        const target = Math.min(numberValue, limit) * factor;
        limitValue = numberLimit * factor;
        if (particles.length < target) {
            for (let i = particles.length; i < target; i++) {
                addParticle(null, null);
            }
        } else if (particles.length > target) {
            particles.splice(0, Math.ceil(particles.length - target));
        }
    }

    /**
     * Emits quantity particles per emitter every emitDelay ms, spread
     * over the emitter's size.
     * @param {Object} delta - frame delta
     */
    function updateEmitters(delta) {
        for (const e of emitters) {
            if (e.first) {
                e.first = false;
                e.currentEmitDelay = e.emitDelay;
            }
            e.currentEmitDelay += delta.value;
            if (e.currentEmitDelay >= e.emitDelay) {
                const quantity = rangeValue(e.quantity);
                for (let i = 0; i < quantity; i++) {
                    addParticle({
                        x: e.position.x + e.esize.width * (getRandom() - 0.5),
                        y: e.position.y + e.esize.height * (getRandom() - 0.5)
                    }, e.direction);
                }
                e.currentEmitDelay -= e.emitDelay;
            }
        }
    }

    /**
     * BaseMover: unit velocity decays, then is scaled by moveSpeed =
     * speed * retina * sizeFactor * delta.factor / 2; applies gravity,
     * drift and the gravity speed cap.
     * @param {Object} p - particle
     * @param {Object} delta - frame delta
     */
    function moveParticle(p, delta) {
        if (!move.enable) {
            return;
        }
        const sizeFactor = move.size ? p.size.value / (rangeMax(sizeValue) * ratio) : 1;
        const deltaFactor = delta.factor || 1;
        const moveSpeed = p.moveSpeed * sizeFactor * deltaFactor / 2;
        if (move.gravity.enable && moveSpeed) {
            const gf = move.gravity.inverse ? -1 : 1;
            p.velocity.y += gf * move.gravity.acceleration * deltaFactor / (60 * moveSpeed);
        }
        if (p.moveDrift && moveSpeed) {
            p.velocity.x += p.moveDrift * deltaFactor / (60 * moveSpeed);
        }
        p.velocity.x *= p.moveDecay;
        p.velocity.y *= p.moveDecay;
        let vx = p.velocity.x * moveSpeed;
        let vy = p.velocity.y * moveSpeed;
        if (move.gravity.enable && move.gravity.maxSpeed > 0) {
            const maxSpeed = move.gravity.maxSpeed * ratio;
            const gf = move.gravity.inverse ? -1 : 1;
            if (gf * vy >= maxSpeed) {
                vy = gf * maxSpeed;
                p.velocity.y = vy / moveSpeed;
            }
        }
        p.position.x += vx;
        p.position.y += vy;
    }

    /**
     * ParallaxMover: eases the draw offset toward (mouse - center) *
     * radius / force.
     * @param {Object} p - particle
     */
    function parallaxMove(p) {
        if (!parallax.enable || !mouse.position) {
            return;
        }
        const factor = p.size.value / parallax.force;
        const tx = (mouse.position.x - size.width / 2) * factor;
        const ty = (mouse.position.y - size.height / 2) * factor;
        p.offset.x += (tx - p.offset.x) / parallax.smooth;
        p.offset.y += (ty - p.offset.y) / parallax.smooth;
    }

    /**
     * Repulser: displaces particles away from the mouse within
     * repulseDistance, ease-out-quad.
     */
    function hoverRepulse() {
        if (!hoverEnabled || hoverModes.indexOf('repulse') < 0 || mouse.status !== 'pointermove' || !mouse.position) {
            return;
        }
        const R = repulseDistance * ratio;
        if (!R || R < 0) {
            return;
        }
        for (const p of particles) {
            const qx = p.position.x + p.offset.x - mouse.position.x;
            const qy = p.position.y + p.offset.y - mouse.position.y;
            const qdist = Math.sqrt(qx * qx + qy * qy);
            if (qdist > R && qdist > p.size.value) {
                continue;
            }
            const dx = p.position.x - mouse.position.x;
            const dy = p.position.y - mouse.position.y;
            const dist = Math.sqrt(dx * dx + dy * dy);
            const v = 1 - dist / R;
            const ease = 1 - (1 - v) * (1 - v);
            const f = clamp(ease * repulseSpeed * repulseFactor, 0, repulseMaxSpeed);
            if (!dist) {
                p.position.x += repulseSpeed * repulseFactor;
                p.position.y += repulseSpeed * repulseFactor;
            } else {
                p.position.x += dx / dist * f;
                p.position.y += dy / dist * f;
            }
        }
    }

    /**
     * Advances the wobble angle and offsets the position sideways
     * (x by cos, y by |sin|).
     * @param {Object} p - particle with wobble state
     * @param {Object} delta - frame delta
     */
    function wobbleUpdate(p, delta) {
        const angleSpeed = p.wobble.angleSpeed * delta.factor;
        const moveSpeed = p.wobble.moveSpeed * delta.factor;
        const distance = moveSpeed * p.wobbleDistance / (1000 / 60);
        p.wobble.angle += angleSpeed;
        if (p.wobble.angle > DOUBLE_PI) {
            p.wobble.angle -= DOUBLE_PI;
        }
        p.position.x += distance * Math.cos(p.wobble.angle);
        p.position.y += distance * Math.abs(Math.sin(p.wobble.angle));
    }

    /**
     * Out-mode tables per side (bounds = position +/- radius): out wraps
     * to the opposite edge with a random other-axis coordinate, bounce
     * mirrors the velocity at the edge.
     * @type {Object<string, Object>}
     */
    const OUT_WRAP = {
        bottom: { axis: 'y', pos: (r) => -r, other: 'x', otherMax: () => size.width, inside: (b) => b.top > size.height },
        left: { axis: 'x', pos: (r) => size.width + r, other: 'y', otherMax: () => size.height, inside: (b) => b.right < 0 },
        right: { axis: 'x', pos: (r) => -r, other: 'y', otherMax: () => size.height, inside: (b) => b.left > size.width },
        top: { axis: 'y', pos: (r) => size.height + r, other: 'x', otherMax: () => size.width, inside: (b) => b.bottom < 0 }
    };
    const OUT_BOUNCE = {
        bottom: { inside: (b, p) => b.bottom >= size.height && p.velocity.y > 0, apply: (p, r) => { p.velocity.y *= -1; p.position.y = size.height - r; } },
        left: { inside: (b, p) => b.left <= 0 && p.velocity.x < 0, apply: (p, r) => { p.velocity.x *= -1; p.position.x = r; } },
        right: { inside: (b, p) => b.right >= size.width && p.velocity.x > 0, apply: (p, r) => { p.velocity.x *= -1; p.position.x = size.width - r; } },
        top: { inside: (b, p) => b.top <= 0 && p.velocity.y < 0, apply: (p, r) => { p.velocity.y *= -1; p.position.y = r; } }
    };

    /**
     * Applies the configured out mode per side.
     * @param {Object} p - particle
     */
    function outModesUpdate(p) {
        const r = p.size.value;
        const b = {
            top: p.position.y - r,
            bottom: p.position.y + r,
            left: p.position.x - r,
            right: p.position.x + r
        };
        checkSide(p, outModes.bottom, b.top >= size.height, 'bottom', b, r);
        checkSide(p, outModes.left, b.right <= 0, 'left', b, r);
        checkSide(p, outModes.right, b.left >= size.width, 'right', b, r);
        checkSide(p, outModes.top, b.bottom <= 0, 'top', b, r);
    }

    /**
     * @param {Object} p - particle
     * @param {string} mode - 'destroy'/'none'/'out'/'bounce'
     * @param {boolean} notInside - fully left via this side
     * @param {string} direction - side name
     * @param {Object} b - bounds {top, bottom, left, right}
     * @param {number} r - radius
     */
    function checkSide(p, mode, notInside, direction, b, r) {
        if (!notInside || p.destroyed) {
            return;
        }
        if (mode === 'destroy' || mode === 'none') {
            p.destroyed = true;
            return;
        }
        if (mode === 'out') {
            const w = OUT_WRAP[direction];
            if (!w.inside(b)) {
                return;
            }
            if (!move.warp) {
                p.position[w.other] = getRandom() * w.otherMax();
                p.initialPosition[w.other] = p.position[w.other];
            }
            p.position[w.axis] = w.pos(r);
            p.initialPosition[w.axis] = p.position[w.axis];
            return;
        }
        if (mode === 'bounce') {
            const bn = OUT_BOUNCE[direction];
            if (bn.inside(b, p)) {
                bn.apply(p, r);
            }
        }
    }

    /**
     * Linker.interact: rebuilds p.links (each pair once, opacity
     * (1 - dist/max) * opacity) for particles fully inside the canvas.
     */
    function linksPass() {
        for (const p of particles) {
            p.links = [];
        }
        for (let i = 0; i < particles.length; i++) {
            const p1 = particles[i];
            if (p1.destroyed) {
                continue;
            }
            const pos1 = { x: p1.position.x + p1.offset.x, y: p1.position.y + p1.offset.y };
            if (pos1.x < 0 || pos1.y < 0 || pos1.x > size.width || pos1.y > size.height) {
                continue;
            }
            for (let j = i + 1; j < particles.length; j++) {
                const p2 = particles[j];
                if (p2.destroyed) {
                    continue;
                }
                const pos2 = { x: p2.position.x + p2.offset.x, y: p2.position.y + p2.offset.y };
                if (pos2.x < 0 || pos2.y < 0 || pos2.x > size.width || pos2.y > size.height) {
                    continue;
                }
                const dx = pos1.x - pos2.x;
                const dy = pos1.y - pos2.y;
                const dist = Math.sqrt(dx * dx + dy * dy);
                if (dist > p1.linksDistance) {
                    continue;
                }
                p1.links.push({ dest: p2, opacity: (1 - dist / p1.linksDistance) * p1.linksOpacity });
            }
        }
    }

    /**
     * @param {Object} p - particle
     * @returns {Object} fill {h, s, l}, darkened/enlightened on the
     * roll's back face
     */
    function getFillColor(p) {
        const c = p.color;
        if (p.roll && p.rollAlter) {
            const backFactor = p.roll.horizontal && p.roll.vertical ? 2 : 1;
            const backSum = p.roll.horizontal ? Math.PI / 2 : 0;
            const rolled = Math.floor((p.roll.angle + backSum) / (Math.PI / backFactor)) % 2;
            if (rolled === 1) {
                return {
                    h: c.h,
                    s: c.s,
                    l: c.l + (p.rollAlter.type === 'darken' ? -1 : 1) * p.rollAlter.value
                };
            }
        }
        return c;
    }

    /**
     * Adds the shape (circle, square/edge, star, cached emoji image) to
     * the current path at the origin.
     * @param {Object} p - particle
     * @param {number} radius - current radius
     * @param {number} opacity - alpha for the emoji image
     */
    function drawShape(p, radius, opacity) {
        if (p.shape === 'circle') {
            ctx.arc(0, 0, radius, 0, DOUBLE_PI, false);
        } else if (p.shape === 'square' || p.shape === 'edge') {
            const fixedRadius = radius / Math.sqrt(2);
            ctx.rect(-fixedRadius, -fixedRadius, fixedRadius * 2, fixedRadius * 2);
        } else if (p.shape === 'star') {
            ctx.moveTo(0, -radius);
            for (let i = 0; i < p.sides; i++) {
                ctx.rotate(Math.PI / p.sides);
                ctx.lineTo(0, -radius * p.starInset);
                ctx.rotate(Math.PI / p.sides);
                ctx.lineTo(0, -radius);
            }
        } else if (p.shape === 'emoji' && p.emojiImage) {
            const diameter = p.emojiImage.width;
            const r = diameter * 0.5;
            const prevAlpha = ctx.globalAlpha;
            ctx.globalAlpha = opacity;
            ctx.drawImage(p.emojiImage, -r, -r, diameter, diameter);
            ctx.globalAlpha = prevAlpha;
        }
    }

    function drawLinks(p) {
        if (!p.links.length || !p.linksColor) {
            return;
        }
        const pos1 = { x: p.position.x + p.offset.x, y: p.position.y + p.offset.y };
        for (const link of p.links) {
            const p2 = link.dest;
            const pos2 = { x: p2.position.x + p2.offset.x, y: p2.position.y + p2.offset.y };
            const dx = pos1.x - pos2.x;
            const dy = pos1.y - pos2.y;
            const dist = Math.sqrt(dx * dx + dy * dy);
            if (dist > p.linksDistance) {
                continue;
            }
            ctx.lineWidth = p.linksWidth;
            ctx.strokeStyle = rgbStyle(p.linksColor, link.opacity);
            ctx.beginPath();
            ctx.moveTo(pos1.x, pos1.y);
            ctx.lineTo(pos2.x, pos2.y);
            ctx.closePath();
            ctx.stroke();
        }
    }

    /**
     * Canvas.drawParticle: setTransform with rotation merged with tilt
     * (skew) and roll factors at the particle position, then stroke/fill.
     * @param {Object} p - particle
     */
    function drawParticle(p) {
        if (p.destroyed) {
            return;
        }
        const radius = p.size.value;
        if (radius <= 0) {
            return;
        }
        const opacity = p.opacity ? p.opacity.value : 1;
        const fill = getFillColor(p);
        const stroke = p.strokeColor || fill;
        const pos = { x: p.position.x + p.offset.x, y: p.position.y + p.offset.y };
        const angle = p.rotation;
        const cos = Math.cos(angle);
        const sin = Math.sin(angle);
        const rotating = !!angle;
        let ta = 1;
        let tb = 0;
        let tc = 0;
        let td = 1;
        if (p.tilt) {
            tb = Math.cos(p.tilt.value) * p.tilt.cosDirection;
            tc = Math.sin(p.tilt.value) * p.tilt.sinDirection;
        }
        if (p.roll) {
            if (p.roll.horizontal) {
                ta = Math.cos(p.roll.angle);
            }
            if (p.roll.vertical) {
                td = Math.sin(p.roll.angle);
            }
        }
        const a = cos * ta;
        const b = rotating ? sin * tb : tb;
        const c = rotating ? -sin * tc : tc;
        const d = cos * td;
        ctx.setTransform(a, b, c, d, pos.x, pos.y);
        ctx.fillStyle = hslStyle(fill, opacity);
        ctx.lineWidth = p.strokeWidth || 0;
        ctx.strokeStyle = hslStyle(stroke, p.strokeOpacity !== undefined ? p.strokeOpacity : opacity);
        ctx.beginPath();
        drawShape(p, radius, opacity);
        if (p.shapeClose) {
            ctx.closePath();
        }
        if (p.strokeWidth > 0) {
            ctx.stroke();
        }
        if (p.shapeFill) {
            ctx.fill();
        }
        ctx.setTransform(1, 0, 0, 1, 0, 0);
    }

    /**
     * One step: clear, emit, move (with resize factor), repulse, update
     * animations/out-modes, drop destroyed, rebuild links, draw.
     * @param {Object} delta - frame delta
     */
    function updateAndDraw(delta) {
        ctx.clearRect(0, 0, size.width, size.height);
        updateEmitters(delta);
        const rf = resizeFactor;
        for (const p of particles) {
            if (rf) {
                p.position.x *= rf.width;
                p.position.y *= rf.height;
                p.initialPosition.x *= rf.width;
                p.initialPosition.y *= rf.height;
            }
            moveParticle(p, delta);
            parallaxMove(p);
        }
        hoverRepulse();
        for (const p of particles) {
            updateAnimation(p, p.size, true, sizeAnim.destroy || 'none', delta);
            updateAnimation(p, p.opacity, true, opacityAnim.destroy || 'none', delta);
            if (rotateEnabled && p.rotate) {
                updateAnimation(p, p.rotate, false, 'none', delta);
                p.rotation = p.rotate.value;
            }
            if (p.tilt) {
                updateAnimation(p, p.tilt, false, 'none', delta);
            }
            if (p.roll) {
                p.roll.angle += p.roll.speed * delta.factor;
                if (p.roll.angle > DOUBLE_PI) {
                    p.roll.angle -= DOUBLE_PI;
                }
            }
            if (p.wobble) {
                wobbleUpdate(p, delta);
            }
            outModesUpdate(p);
        }
        particles = particles.filter(function(p) { return !p.destroyed; });
        if (linksOpt && linksOpt.enable === true) {
            linksPass();
        }
        resizeFactor = null;
        for (const p of particles) {
            drawLinks(p);
            drawParticle(p);
        }
    }

    // ---- frame loop: Container.draw / _nextFrame with fpsLimit gate ----

    function draw(force) {
        let refresh = force === true;
        rafHandle = requestAnimationFrame(function(ts) {
            if (refresh) {
                lastFrameTime = undefined;
                refresh = false;
            }
            nextFrame(ts);
        });
    }

    /**
     * rAF callback: fpsLimit gate, frame delta, updateAndDraw, then the
     * next frame unless paused/hidden.
     * @param {number} ts - rAF timestamp in ms
     */
    function nextFrame(ts) {
        if (lastFrameTime !== undefined && ts < lastFrameTime + 1000 / FPS_LIMIT) {
            draw(false);
            return;
        }
        if (lastFrameTime === undefined) {
            lastFrameTime = ts;
        }
        const deltaValue = ts - lastFrameTime;
        const deltaFactor = 60 * deltaValue / 1000;
        lastFrameTime = ts;
        if (deltaValue > 1000) {
            draw(false);
            return;
        }
        updateAndDraw({ value: deltaValue, factor: deltaFactor });
        if (!paused && !pageHidden) {
            draw(false);
        }
    }

    /**
     * Container.pause: cancel the rAF; only flag paused when the page is
     * NOT hidden, so a visibility pause doesn't override the resume path.
     */
    function pause() {
        if (rafHandle) {
            cancelAnimationFrame(rafHandle);
            rafHandle = 0;
        }
        if (!pageHidden) {
            paused = true;
        }
    }

    function play(force) {
        paused = false;
        draw(force === true);
    }

    // ---- interactivity (EventListeners) ----
    // The configs use detectsOn: "canvas": the listeners attach to the canvas
    // element itself, exactly like tsparticles. The canvas paints at z-index 0 —
    // below all positioned/clickable elements (tiles are relative, widgets and
    // header links z-10, header z-50) — so ONLY direct clicks on the canvas
    // register; clicks on content land on the elements above it and never
    // reach the canvas.

    /**
     * Event to canvas coordinates (scaled by the retina ratio).
     * @param {PointerEvent|TouchEvent} e - DOM event
     * @returns {Object} {x, y} in canvas px
     */
    function eventPosition(e) {
        const rect = canvas.getBoundingClientRect();
        let cx;
        let cy;
        if (e.touches && e.touches.length) {
            const t = e.touches[e.touches.length - 1];
            cx = t.clientX;
            cy = t.clientY;
        } else {
            cx = e.clientX;
            cy = e.clientY;
        }
        return { x: (cx - rect.left) * ratio, y: (cy - rect.top) * ratio };
    }

    function onPointerMove(e) {
        mouse.position = eventPosition(e);
        mouse.status = 'pointermove';
    }

    function onPointerDown(e) {
        mouse.clicking = true;
        mouse.position = eventPosition(e);
    }

    /**
     * pointerup: toggles pause for the click 'pause' mode (only when not
     * page-hidden).
     */
    function onPointerUp() {
        if (clickEnabled && mouse.position) {
            for (const mode of clickModes) {
                if (mode === 'pause') {
                    if (!paused && !pageHidden) {
                        pause();
                    } else {
                        play(false);
                    }
                }
            }
        }
        mouse.clicking = false;
    }

    function onPointerLeave() {
        mouse.position = null;
        mouse.status = 'pointerleave';
        mouse.clicking = false;
    }

    function onTouch(e) {
        onPointerMove(e);
    }

    function onTouchEnd() {
        onPointerUp();
        window.setTimeout(function() {
            mouse.position = null;
            mouse.status = 'pointerleave';
            mouse.clicking = false;
        }, 500);
    }

    /**
     * visibilitychange: pause when hidden (pauseOnBlur), resume or
     * force-redraw when shown.
     */
    function onVisibilityChange() {
        if (document.hidden) {
            pageHidden = true;
            pause();
        } else {
            pageHidden = false;
            if (!paused && !pageHidden) {
                play(true);
            } else {
                draw(true);
            }
        }
    }

    function onIntersect(entries) {
        for (const entry of entries) {
            if (entry.target !== canvas) {
                continue;
            }
            if (entry.isIntersecting) {
                play(false);
            } else {
                pause();
            }
        }
    }

    function onResize() {
        window.clearTimeout(resizeTimer);
        resizeTimer = window.setTimeout(windowResize, resizeDelay);
    }

    /**
     * Resizes the backing store to cssSize * ratio and recomputes the
     * emitter geometry.
     * @param {number} newCssW - CSS width px
     * @param {number} newCssH - CSS height px
     */
    function applyCanvasSize(newCssW, newCssH) {
        cssW = newCssW;
        cssH = newCssH;
        canvas.width = newCssW * ratio;
        canvas.height = newCssH * ratio;
        size = { width: canvas.width, height: canvas.height };
        for (const e of emitters) {
            calcEmitterGeometry(e);
        }
    }

    /**
     * On a css-size change: scale particle positions by the ratio on
     * the next frame (resizeFactor) and re-apply the density count.
     */
    function windowResize() {
        const newCssW = canvas.offsetWidth || window.innerWidth;
        const newCssH = canvas.offsetHeight || window.innerHeight;
        if (newCssW === cssW && newCssH === cssH) {
            return;
        }
        const oldCssW = cssW;
        const oldCssH = cssH;
        applyCanvasSize(newCssW, newCssH);
        resizeFactor = { width: newCssW / oldCssW, height: newCssH / oldCssH };
        setDensity();
    }

    /**
     * Attaches pointer/touch, visibilitychange, resize (ResizeObserver)
     * and intersection (pauseOnOutsideViewport) listeners.
     */
    function addListeners() {
        canvas.addEventListener('pointermove', onPointerMove, { passive: true });
        canvas.addEventListener('pointerdown', onPointerDown, { passive: true });
        if (clickEnabled) {
            canvas.addEventListener('pointerup', onPointerUp, { passive: true });
        }
        canvas.addEventListener('pointerleave', onPointerLeave, { passive: true });
        canvas.addEventListener('touchstart', onTouch, { passive: true });
        canvas.addEventListener('touchmove', onTouch, { passive: true });
        canvas.addEventListener('touchend', onTouchEnd, { passive: true });
        canvas.addEventListener('touchcancel', onTouchEnd, { passive: true });
        document.addEventListener('visibilitychange', onVisibilityChange);
        if (resizeEnabled) {
            if (typeof ResizeObserver !== 'undefined') {
                resizeObserver = new ResizeObserver(onResize);
                resizeObserver.observe(canvas);
            } else {
                window.addEventListener('resize', onResize);
            }
        }
        if (typeof IntersectionObserver !== 'undefined') {
            intersectionObserver = new IntersectionObserver(onIntersect);
            intersectionObserver.observe(canvas);
        }
    }

    function init() {
        ratio = window.devicePixelRatio || 1;
        ctx = canvas.getContext('2d');
        applyCanvasSize(canvas.offsetWidth || window.innerWidth, canvas.offsetHeight || window.innerHeight);
        setDensity();
        addListeners();
        play(true);
    }

    init();
})();
