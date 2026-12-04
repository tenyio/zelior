import { createContext, useContext } from "react"

export const DefaultPageSizeContext = createContext(10)

export function useDefaultPageSize() {
  return useContext(DefaultPageSizeContext)
}
