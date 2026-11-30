/* Character animation adapted from CareerCompass (MIT).
   https://github.com/arsh342/careercompass
   License distributed in public/licenses/careercompass.txt. */

"use client"

import { useEffect, useRef, type CSSProperties } from "react"

import styles from "./login-mascots.module.css"

export type LoginMascotMood = "idle" | "username" | "password" | "revealed"
type Expression = "idle" | "error" | "success"

const actors = [
  { color: "purple", faceX: [-46, 18], faceY: [-8, 5], eyeTravel: 5, sclera: true },
  { color: "black", faceX: [-15, 15], faceY: [-10, 10], eyeTravel: 4, sclera: true },
  { color: "orange", faceX: [-46, 20], faceY: [-18, 20], eyeTravel: 5, sclera: false },
  { color: "yellow", faceX: [-15, 15], faceY: [-10, 10], eyeTravel: 5, sclera: false },
] as const

const confettiColors = ["#ff6b6b", "#4ecdc4", "#ffe66d", "#a78bfa", "#ff9b6b", "#6bcb77", "#4d96ff"]

function clamp(value: number, min: number, max: number) {
  return Math.min(max, Math.max(min, value))
}

function faceOffset(delta: number, [min, max]: readonly [number, number]) {
  return `${clamp(delta * Math.max(-min, max) / 300, min, max)}px`
}

function repeatAnimation(run: (active: boolean) => void, delay: () => number, duration: number) {
  let timeout: number

  function schedule() {
    timeout = window.setTimeout(() => {
      run(true)
      timeout = window.setTimeout(() => {
        run(false)
        schedule()
      }, duration)
    }, delay())
  }

  schedule()
  return () => {
    window.clearTimeout(timeout)
    run(false)
  }
}

export function LoginMascots({ mood, expression }: { mood: LoginMascotMood; expression: Expression }) {
  const sceneRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const scene = sceneRef.current
    if (!scene) return

    const actorsInScene = Array.from(scene.querySelectorAll<HTMLElement>("[data-mascot]"))
    const eyesByActor = actorsInScene.map((actor) => Array.from(actor.querySelectorAll<HTMLElement>("[data-eye]")))
    const motion = window.matchMedia("(prefers-reduced-motion: reduce)")
    let frame = 0
    let pointerX = 0
    let pointerY = 0
    let centers: { x: number; y: number }[] = []
    let stopBlinking: (() => void)[] = []

    function updateCenters() {
      const rect = scene!.getBoundingClientRect()
      centers = actorsInScene.map((actor) => ({
        x: rect.left + actor.offsetLeft + actor.offsetWidth / 2,
        y: rect.top + actor.offsetTop + actor.offsetHeight / 3,
      }))
    }

    function updateGaze() {
      frame = 0
      if (centers.length === 0) return
      // Read all positions before changing any transform.
      const eyePositions = eyesByActor.map((eyes) => eyes.map((eye) => eye.getBoundingClientRect()))
      actorsInScene.forEach((actor, index) => {
        const spec = actors[index]
        const dx = pointerX - centers[index].x
        const dy = pointerY - centers[index].y
        actor.style.setProperty("--face-x", faceOffset(dx, spec.faceX))
        actor.style.setProperty("--face-y", faceOffset(dy, spec.faceY))
        actor.style.setProperty("--body-skew", `${clamp(-dx / 120, -6, 6)}deg`)

        eyesByActor[index].forEach((eye, eyeIndex) => {
          const { left, top, width, height } = eyePositions[index][eyeIndex]
          const x = pointerX - left - width / 2
          const y = pointerY - top - height / 2
          const distance = Math.max(1, Math.hypot(x, y))
          const travel = Math.min(spec.eyeTravel, distance)
          eye.style.setProperty("--gaze-x", `${x * travel / distance}px`)
          eye.style.setProperty("--gaze-y", `${y * travel / distance}px`)
        })
      })
    }

    function trackPointer(event: PointerEvent) {
      if (motion.matches || event.pointerType === "touch") return
      pointerX = event.clientX
      pointerY = event.clientY
      if (!frame) frame = window.requestAnimationFrame(updateGaze)
    }

    function syncMotion() {
      stopBlinking.forEach((stop) => stop())
      stopBlinking = motion.matches ? [] : actorsInScene.map((actor) =>
        repeatAnimation((active) => actor.toggleAttribute("data-blink", active), () => 3000 + Math.random() * 4000, 150),
      )
    }

    updateCenters()
    syncMotion()
    window.addEventListener("pointermove", trackPointer, { passive: true })
    window.addEventListener("resize", updateCenters)
    motion.addEventListener("change", syncMotion)
    return () => {
      window.removeEventListener("pointermove", trackPointer)
      window.removeEventListener("resize", updateCenters)
      window.cancelAnimationFrame(frame)
      motion.removeEventListener("change", syncMotion)
      stopBlinking.forEach((stop) => stop())
    }
  }, [])

  useEffect(() => {
    const scene = sceneRef.current
    if (!scene || mood !== "username") return
    scene.setAttribute("data-mutual-gaze", "")
    const timer = window.setTimeout(() => scene.removeAttribute("data-mutual-gaze"), 800)
    return () => {
      window.clearTimeout(timer)
      scene.removeAttribute("data-mutual-gaze")
    }
  }, [mood])

  useEffect(() => {
    const scene = sceneRef.current
    if (!scene || mood !== "revealed") return
    const motion = window.matchMedia("(prefers-reduced-motion: reduce)")
    if (motion.matches) return
    return repeatAnimation(
      (active) => scene.toggleAttribute("data-peek", active && !motion.matches),
      () => 2000 + Math.random() * 3000,
      800,
    )
  }, [mood])

  return (
    <div ref={sceneRef} className={styles.scene} aria-hidden="true" data-mood={mood} data-expression={expression}>
      {actors.map(({ color, sclera }) => (
        <div className={`${styles.actor} ${styles[color]}`} data-mascot={color} key={color}>
          <div className={styles.body}>
            <div className={styles.eyes}>
              {[0, 1].map((eye) => (
                <div data-eye="" className={sclera ? styles.eyeball : styles.dot} key={eye}>
                  <span />
                </div>
              ))}
            </div>
            {color !== "black" && <span className={styles.mouth} />}
          </div>
        </div>
      ))}
      {expression === "success" && (
        <div className={styles.confetti}>
          {Array.from({ length: 180 }, (_, index) => (
            <span
              key={index}
              style={{
                "--paper-color": confettiColors[index % confettiColors.length],
                "--paper-x": `${(index * 37.61) % 100}%`,
                "--paper-width": `${4 + index % 7}px`,
                "--paper-delay": `${((index * 53) % 2000)}ms`,
                "--paper-duration": `${4500 + (index * 73) % 2000}ms`,
              } as CSSProperties}
            />
          ))}
        </div>
      )}
    </div>
  )
}
