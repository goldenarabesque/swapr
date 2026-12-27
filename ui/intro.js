"use strict";

// Opening animation, about one second: the two rings of the Swapr mark slide
// across each other and settle (the swap), the name comes in, then the mark
// flies to its spot in the header while the signed-in account's colours bloom
// behind the window and its pieces come in, one after the other.
// A click or a key skips it; it is off when Windows asks for less motion.
// In Swapr's own window it waits until the page is ready (fonts, accounts,
// the blurred card behind), so it plays in one go instead of stuttering while
// the engine is still loading; at most 1.5 s.

(() => {
  const intro = document.getElementById("intro");
  if (!intro) return;
  const body = document.body;
  const end = () => { intro.remove(); body.classList.remove("intro-on"); };
  if (!intro.animate || matchMedia("(prefers-reduced-motion: reduce)").matches) {
    end();
    return;
  }

  const q = (s) => intro.querySelector(s);
  const EASE = "cubic-bezier(.2, .8, .2, 1)";
  const entrance = [];
  const play = (el, frames, opts, list = entrance) => {
    if (!el) return null;
    const a = el.animate(frames, { fill: "both", easing: EASE, ...opts });
    list.push(a);
    return a;
  };
  const from = (style) => [{ opacity: 0, ...style }, { opacity: 1, transform: "none", filter: "blur(0px)" }];

  const wrap = q(".intro-mark-wrap");
  let hold = null;
  let leaving = false;
  let leave = () => {};

  // 1. Entrance: the rings come from either side, cross a little, settle.
  function begin() {
    const cross = (dx) => [
      { opacity: 0, transform: `translateX(${dx}px)` },
      { opacity: 1, transform: `translateX(${-dx * 0.22}px)`, offset: 0.62 },
      { opacity: 1, transform: "none" },
    ];
    play(q(".intro-c1"), cross(-11), { duration: 760, delay: 60, easing: "cubic-bezier(.45, 0, .2, 1)" });
    play(q(".intro-c2"), cross(11), { duration: 760, delay: 60, easing: "cubic-bezier(.45, 0, .2, 1)" });
    play(q(".intro-glow"), [{ opacity: 0, transform: "scale(.6)" }, { opacity: 1, transform: "scale(1.05)", offset: 0.55 }, { opacity: 0.55, transform: "scale(1)" }],
      { duration: 900, delay: 260 });
    [...q(".intro-word").children].forEach((letter, i) =>
      play(letter, from({ transform: "translateY(14px)", filter: "blur(4px)" }), { duration: 480, delay: 380 + i * 45 }));
    play(q(".intro-tag"), from({ transform: "translateY(6px)" }), { duration: 420, delay: 600 });
    // A pause on the full mark, then it leaves.
    hold = play(q(".intro-bg"), [{ opacity: 1 }, { opacity: 1 }], { duration: 1000, easing: "linear" });
    hold.finished.then(leave, leave);
  }

  // 2. Exit: the mark flies to the header, the rest fades, the colours bloom.
  leave = () => {
    if (leaving) return;
    leaving = true;
    removeEventListener("keydown", leave, true);
    entrance.forEach((a) => a.finish()); // a skip lands on the finished picture
    intro.classList.add("leaving");
    body.classList.remove("intro-on");

    const target = document.querySelector(".brand .mark");
    const exit = [];
    play(q(".intro-word"), [{ opacity: 1 }, { opacity: 0, transform: "translateY(-8px)" }], { duration: 240 }, exit);
    play(q(".intro-tag"), [{ opacity: 1 }, { opacity: 0, transform: "translateY(-6px)" }], { duration: 220 }, exit);
    play(q(".intro-glow"), [{ opacity: 0.55 }, { opacity: 0 }], { duration: 260 }, exit);
    play(q(".intro-bg"), [{ opacity: 1 }, { opacity: 0 }], { duration: 620, delay: 120 }, exit);
    const back = document.querySelector(".backdrop");
    if (back) back.animate([{ transform: "scale(1.12)", filter: "brightness(.6)" }, { transform: "none", filter: "none" }],
      { duration: 1100, delay: 80, easing: EASE, fill: "backwards" });
    if (target) {
      const a = wrap.getBoundingClientRect();
      const b = target.getBoundingClientRect();
      const dx = b.left + b.width / 2 - (a.left + a.width / 2);
      const dy = b.top + b.height / 2 - (a.top + a.height / 2);
      target.style.opacity = "0";
      const fly = play(wrap, [{ transform: "none" }, { transform: `translate(${dx}px, ${dy}px) scale(${b.width / a.width})` }],
        { duration: 620, easing: "cubic-bezier(.7, 0, .2, 1)" }, exit);
      fly.finished.then(() => { target.style.opacity = ""; intro.remove(); }, end);
    } else {
      play(wrap, [{ opacity: 1 }, { opacity: 0 }], { duration: 300 }, exit).finished.then(end, end);
    }
    reveal();
  };

  // The window's pieces come in one after the other.
  function reveal() {
    const steps = [];
    const add = (el, transform, delay) => { if (el) steps.push([el, transform, delay]); };
    add(document.querySelector(".brand-text"), "translateX(-10px)", 260);
    document.querySelectorAll(".top-actions > *").forEach((el, i) => add(el, "translateY(-6px)", 300 + i * 50));
    add(document.querySelector("#update-banner:not([hidden])"), "translateY(10px)", 160);
    add(document.getElementById("hero"), "translateY(16px) scale(.985)", 180);
    add(document.querySelector(".section-head"), "translateY(10px)", 250);
    document.querySelectorAll("#accounts > li").forEach((el, i) => add(el, "translateY(14px)", 290 + Math.min(i, 8) * 55));
    add(document.querySelector(".dock"), "translateY(22px)", 330);
    for (const [el, transform, delay] of steps) {
      el.animate([{ opacity: 0, transform }, { opacity: 1, transform: "none" }],
        { duration: 560, delay, easing: EASE, fill: "backwards" });
    }
  }

  intro.addEventListener("pointerdown", leave);
  addEventListener("keydown", leave, true);

  if (window.chrome && window.chrome.webview) {
    let started = false;
    const go = () => {
      if (started) return;
      started = true;
      // two frames: the ready page is on screen before the first animated one
      requestAnimationFrame(() => requestAnimationFrame(begin));
    };
    document.addEventListener("swapr:ready", go, { once: true });
    setTimeout(go, 1500);
  } else {
    begin();
  }
})();
