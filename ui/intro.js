"use strict";

// Opening animation, about one second: the Swapr mark pops in, its two
// arrows slide into place (the swap), a light sweeps across it, then it
// flies to its spot in the header while the window fills in, piece by piece.
// A click or a key skips it; it is off when Windows asks for less motion.
// Everything runs on animations (no timers), so it can be slowed down whole.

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
  const SPRING = "cubic-bezier(.34, 1.5, .64, 1)";
  const entrance = [];
  const play = (el, frames, opts, list = entrance) => {
    if (!el) return null;
    const a = el.animate(frames, { fill: "both", easing: EASE, ...opts });
    list.push(a);
    return a;
  };
  const from = (style) => [{ opacity: 0, ...style }, { opacity: 1, transform: "none", filter: "blur(0px)" }];

  // 1. Entrance.
  const mark = q(".intro-mark");
  const wrap = q(".intro-mark-wrap");
  play(mark, from({ transform: "scale(.55) rotate(-14deg)", filter: "blur(10px)" }), { duration: 560, easing: SPRING });
  play(q(".intro-a1"), from({ transform: "translateX(-9px)" }), { duration: 440, delay: 170 });
  play(q(".intro-a2"), from({ transform: "translateX(9px)" }), { duration: 440, delay: 230 });
  play(q(".intro-shine"), [{ transform: "translateX(-8px)" }, { transform: "translateX(52px)" }],
    { duration: 700, delay: 420, easing: "cubic-bezier(.45, 0, .2, 1)" });
  play(q(".intro-ring"), [{ opacity: 0.6, transform: "scale(.7)" }, { opacity: 0, transform: "scale(2.2)" }],
    { duration: 950, delay: 140, easing: "cubic-bezier(.1, .6, .3, 1)" });
  [...q(".intro-word").children].forEach((letter, i) =>
    play(letter, from({ transform: "translateY(16px)", filter: "blur(4px)" }), { duration: 480, delay: 320 + i * 45 }));
  play(q(".intro-tag"), from({ transform: "translateY(6px)" }), { duration: 420, delay: 560 });
  // A pause on the full mark, then it leaves.
  const hold = play(q(".intro-bg"), [{ opacity: 1 }, { opacity: 1 }], { duration: 980, easing: "linear" });

  // 2. Exit: the mark flies to the header, the rest fades, the window fills in.
  let leaving = false;
  const leave = () => {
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
    play(q(".intro-bg"), [{ opacity: 1 }, { opacity: 0 }], { duration: 460, delay: 120 }, exit);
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

  hold.finished.then(leave, leave);
  intro.addEventListener("pointerdown", leave);
  addEventListener("keydown", leave, true);
})();
