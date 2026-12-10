import { createContext, useContext } from 'react'
import type { Api } from './api'

const ApiContext = createContext<Api | null>(null)

export const ApiProvider = ApiContext.Provider

export function useApi(): Api {
  const value = useContext(ApiContext)
  if (!value) throw new Error('useApi needs an ApiProvider')
  return value
}
