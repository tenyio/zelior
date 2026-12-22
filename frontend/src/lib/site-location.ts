export function siteLocation(pathname: string, signedIn: boolean) {
  const requestedHref = pathname.replace(/\/$/, "") || "/"
  const home = requestedHref === "/" || (requestedHref === "/login" && signedIn)
  return { home, requestedHref }
}
