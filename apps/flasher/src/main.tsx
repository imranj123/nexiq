import '@fontsource/hanken-grotesk/400.css'
import '@fontsource/hanken-grotesk/500.css'
import '@fontsource/hanken-grotesk/600.css'
import '@/components/lime/styles.css'
import '@/styles/app.css'

import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { App } from '@/App'
import { ToastProvider } from '@/components/lime/ui/toast'
import { api } from '@/lib/api'
import { ApiProvider } from '@/lib/api-context'
import { LimePortalProvider } from '@/lib/lime/portal'

// Follow the system's light or dark appearance, live. Lime turns dark under [data-theme="dark"].
const dark = window.matchMedia('(prefers-color-scheme: dark)')
const applyTheme = () => {
  document.documentElement.dataset.theme = dark.matches ? 'dark' : 'light'
}
applyTheme()
dark.addEventListener('change', applyTheme)

api().then((client) => {
  createRoot(document.getElementById('root')!).render(
    <StrictMode>
      <LimePortalProvider>
        <ToastProvider>
          <ApiProvider value={client}>
            <App />
          </ApiProvider>
        </ToastProvider>
      </LimePortalProvider>
    </StrictMode>,
  )
})
