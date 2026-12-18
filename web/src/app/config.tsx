import { createContext, useContext } from 'react'
import type { AppConfig } from '../model/types'

const fallback: AppConfig = { mode: 'demo', repos: [] }

const ConfigContext = createContext<AppConfig>(fallback)

export const ConfigProvider = ConfigContext.Provider

export const useConfig = (): AppConfig => useContext(ConfigContext)
