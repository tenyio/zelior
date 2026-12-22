export type SettingsProps = {
  token: string
  onExpired: (token: string) => void
  can: (permission: string) => boolean
  onAccessChange: () => void
}
