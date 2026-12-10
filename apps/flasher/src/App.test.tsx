import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { App } from '@/App'
import { ToastProvider } from '@/components/lime/ui/toast'
import { previewApi } from '@/lib/api'
import { ApiProvider } from '@/lib/api-context'
import { LimePortalProvider } from '@/lib/lime/portal'

function renderApp(client = previewApi({ tickMs: 1 })) {
  render(
    <div className="lime">
      <LimePortalProvider>
        <ToastProvider>
          <ApiProvider value={client}>
            <App />
          </ApiProvider>
        </ToastProvider>
      </LimePortalProvider>
    </div>,
  )
  return client
}

describe('App', () => {
  it('waits for a card and shows NEXIQ Screen as coming soon', async () => {
    renderApp(previewApi({ cardPresent: false }))
    expect(await screen.findByRole('heading', { name: 'Put in an SD card' })).toBeInTheDocument()
    const sidebar = screen.getByRole('navigation', { name: 'Sidebar' })
    const nexiq = within(sidebar).getByRole('button', { name: /NEXIQ Screen/ })
    expect(nexiq).toBeDisabled()
    expect(nexiq).toHaveTextContent('Coming soon')
  })

  it('erases and writes a card only after the person confirms', async () => {
    const user = userEvent.setup()
    renderApp()

    expect(await screen.findByRole('heading', { name: 'Which Raspberry Pi is this card for?' })).toBeInTheDocument()
    expect(screen.getByRole('radio', { name: /NEXIQ OS 1 · 1.0.0/ })).toBeChecked()

    await user.click(screen.getByRole('button', { name: 'Erase and write' }))
    const dialog = await screen.findByRole('alertdialog')
    expect(within(dialog).getByText(/This cannot be undone/)).toBeInTheDocument()

    await user.click(within(dialog).getByRole('button', { name: 'Erase and write' }))
    expect(await screen.findByRole('heading', { name: 'Your card is ready' }, { timeout: 4000 })).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Details for technicians' }))
    expect(await screen.findByText(/read back matches the software/)).toBeInTheDocument()
  })

  it('backs out of the confirmation without writing', async () => {
    const user = userEvent.setup()
    renderApp()
    await user.click(await screen.findByRole('button', { name: 'Erase and write' }))
    const dialog = await screen.findByRole('alertdialog')
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }))
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
    expect(screen.getByRole('heading', { name: 'Which Raspberry Pi is this card for?' })).toBeInTheDocument()
  })

  it('offers no software for a model it has none for', async () => {
    const user = userEvent.setup()
    renderApp()
    await user.click(await screen.findByRole('radio', { name: 'Pi 5' }))
    expect(screen.getByRole('heading', { name: 'No software for Raspberry Pi 5 yet' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Erase and write' })).toHaveAttribute('data-disabled')
  })
})
