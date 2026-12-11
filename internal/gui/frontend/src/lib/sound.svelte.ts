// The alert played when a task is done or an agent finishes. The backend
// sends tickbox:done; the sound is a short two-note chime made with Web
// Audio, so it needs no audio file and plays the same everywhere.
export const sound = $state({ on: localStorage.getItem('tickbox-sound') !== 'off' })

export function toggleSound() {
  sound.on = !sound.on
  localStorage.setItem('tickbox-sound', sound.on ? 'on' : 'off')
  if (sound.on) playChime()
}

let ctx: AudioContext | null = null

export function playChime() {
  if (!sound.on) return
  try {
    ctx ??= new AudioContext()
    if (ctx.state === 'suspended') void ctx.resume()
    const start = ctx.currentTime + 0.02
    // A rising major third: reads as "done", not as an error.
    for (const [i, freq] of [880, 1108.73].entries()) {
      const t = start + i * 0.12
      const osc = ctx.createOscillator()
      const gain = ctx.createGain()
      osc.type = 'sine'
      osc.frequency.value = freq
      gain.gain.setValueAtTime(0, t)
      gain.gain.linearRampToValueAtTime(0.18, t + 0.01)
      gain.gain.exponentialRampToValueAtTime(0.0001, t + 0.45)
      osc.connect(gain).connect(ctx.destination)
      osc.start(t)
      osc.stop(t + 0.5)
    }
  } catch {
    // No audio output: stay quiet.
  }
}
