import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './index.css'

async function start() {
  // So sánh trực tiếp import.meta.env để Vite loại bỏ hẳn MSW khỏi bản build thật.
  if (import.meta.env.MODE === 'mock' || import.meta.env.VITE_MOCK === 'true') {
    const { worker } = await import('@symai/api/mock/browser')
    await worker.start({ onUnhandledFrame: 'bypass', quiet: true })
  }
  const { App } = await import('./App')
  createRoot(document.getElementById('root')!).render(
    <StrictMode>
      <App />
    </StrictMode>,
  )
}

void start()
