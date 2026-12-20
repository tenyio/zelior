// Only known legacy console links should take over a public homepage anchor.
export function siteLocation(
  pathname: string,
  fragment: string | undefined,
  signedIn: boolean,
  routes: readonly { href: string }[]
) {
  const path = pathname.replace(/\/$/, "") || "/"
  const hashPath = fragment && "/" + fragment.replace(/^\//, "")
  const legacyHref =
    path === "/" && hashPath && routes.some(({ href }) => href === hashPath)
      ? hashPath
      : undefined
  const requestedHref = legacyHref ?? path
  const home = requestedHref === "/" || (requestedHref === "/login" && signedIn)
  return { home, requestedHref }
}
