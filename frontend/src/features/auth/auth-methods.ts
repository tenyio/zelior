import type { EmailOptions } from "@/lib/api"

export function authMethods(options?: EmailOptions) {
  return {
    login: { primary: true, sms: !!options?.sms?.login },
    register: {
      primary: !!options?.registration,
      sms: !!options?.sms?.registration,
    },
    recover: { primary: !!options?.available, sms: !!options?.sms?.recovery },
  }
}
