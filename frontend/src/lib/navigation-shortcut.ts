export function isNavigationShortcut(
  event: KeyboardEvent,
  key: "b" | "k",
  alreadyOpen: boolean
) {
  if (
    event.defaultPrevented ||
    event.repeat ||
    event.isComposing ||
    event.altKey ||
    event.shiftKey ||
    !(event.ctrlKey || event.metaKey) ||
    event.key.toLowerCase() !== key
  )
    return false

  // A shortcut can dismiss its own panel, but must not open over another one.
  return (
    alreadyOpen ||
    !document.querySelector(
      '[data-state="open"]:is([role="dialog"], [role="alertdialog"], [role="menu"], [role="listbox"])'
    )
  )
}
