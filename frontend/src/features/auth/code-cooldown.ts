// Redis shares one resend interval across purposes for each recipient.
// Keep only pending sends and active countdowns in this tab.
const recipients = new Map<string, number | "sending">()
const listeners = new Set<() => void>()

export function smsRecipient(raw: string) {
  const phone = raw.replace(/[ ()-]/g, "")
  return /^1[3-9]\d{9}$/.test(phone) ? "+86" + phone : phone
}

export function subscribeCodeCooldown(notify: () => void) {
  listeners.add(notify)
  return () => listeners.delete(notify)
}

export function codeCooldown(destination: string) {
  return recipients.get(destination.trim().toLowerCase()) ?? 0
}

export async function requestCode(
  destination: string,
  send: () => Promise<{ interval: number }>
) {
  const recipient = destination.trim().toLowerCase()
  if (!recipient || recipients.has(recipient)) return false

  function update(value: number | "sending") {
    if (value) recipients.set(recipient, value)
    else recipients.delete(recipient)
    for (const notify of listeners) notify()
  }

  update("sending")
  try {
    const { interval } = await send()
    const until = Date.now() + interval * 1000
    function tick() {
      const remaining = Math.max(0, Math.ceil((until - Date.now()) / 1000))
      update(remaining)
      if (remaining) setTimeout(tick, 1000)
    }
    tick()
    return true
  } catch (error) {
    update(0)
    throw error
  }
}
